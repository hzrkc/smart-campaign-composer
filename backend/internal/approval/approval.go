// Package approval binds a reviewed audience to the exact messages to be queued.
package approval

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"smartcampaigncomposer/internal/content"
	"smartcampaigncomposer/internal/segment"
)

var (
	ErrRequest  = errors.New("invalid_request")
	ErrContent  = errors.New("invalid_content")
	ErrSchedule = errors.New("invalid_schedule")
	ErrEmpty    = errors.New("empty_audience")
	ErrChanged  = errors.New("audience_changed")
	ErrConflict = errors.New("idempotency_conflict")
	keyFormat   = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
	revision    = regexp.MustCompile("^[0-9a-f]{64}$")
)

type Request struct {
	ScheduledAt *time.Time
	Key         string
	Revision    string
	Rule        segment.Rule
	content.Templates
}

func (r Request) Normalize() (Request, error) {
	if !keyFormat.MatchString(r.Key) || !revision.MatchString(r.Revision) || r.Rule.Validate() != nil {
		return Request{}, ErrRequest
	}
	if r.ScheduledAt != nil {
		at := *r.ScheduledAt
		_, offset := at.Zone()
		if offset != 0 || at.Year() < 1 || at.Year() > 9999 || at.Nanosecond()%1000 != 0 {
			return Request{}, ErrRequest
		}
		utc := at.UTC()
		r.ScheduledAt = &utc
	}
	r.Templates = r.Templates.Normalized()
	if !content.Validate(r.Templates, nil).Valid {
		return Request{}, ErrContent
	}
	return r, nil
}

// Check the database clock only for a newly reserved campaign. A replay
// remains valid even after the original send time has passed.
func (r Request) ValidateSchedule(approvedAt time.Time) error {
	if r.ScheduledAt != nil && !r.ScheduledAt.After(approvedAt) {
		return ErrSchedule
	}
	return nil
}

type Receipt struct {
	ScheduledAt *time.Time `json:"scheduled_at,omitempty"`
	ID          string     `json:"campaign_id"`
	ApprovedAt  time.Time  `json:"approved_at"`
	segment.Reach
	Total  int  `json:"total_planned_messages"`
	Replay bool `json:"-"`
}

// Member is internal. Ineligible channels have an empty destination.
type Member struct {
	ID                 int64
	Name, Phone, Email string
}

type Audience struct {
	Preview segment.Preview
	Members []Member
}

// The query orders members by user ID. JSON framing keeps field boundaries
// unambiguous. Time alone must not invalidate an unchanged audience.
func Snapshot(rule segment.Rule, members []Member, key []byte) Audience {
	mac := hmac.New(sha256.New, key)
	encoder := json.NewEncoder(mac)
	_ = encoder.Encode(rule)
	var preview segment.Preview
	preview.Matched = len(members)
	for _, m := range members {
		if m.Phone != "" {
			preview.SMS++
		}
		if m.Email != "" {
			preview.Email++
		}
		if m.Phone == "" && m.Email == "" {
			m.Name = ""
		}
		_ = encoder.Encode(m)
	}
	preview.Revision = hex.EncodeToString(mac.Sum(nil))
	return Audience{Preview: preview, Members: members}
}

type Target struct {
	UserID                     int64
	Channel, Destination, Name string
}

func (a Audience) Plan(r Request) ([]Target, error) {
	if !hmac.Equal([]byte(a.Preview.Revision), []byte(r.Revision)) {
		return nil, ErrChanged
	}
	if a.Preview.PlannedMessages() == 0 {
		return nil, ErrEmpty
	}
	recipients := make([]content.Recipient, 0, len(a.Members))
	targets := make([]Target, 0, a.Preview.PlannedMessages())
	for _, m := range a.Members {
		recipients = append(recipients, content.Recipient{FirstName: m.Name, SMS: m.Phone != "", Email: m.Email != ""})
		if m.Phone != "" {
			targets = append(targets, Target{m.ID, "sms", m.Phone, m.Name})
		}
		if m.Email != "" {
			targets = append(targets, Target{m.ID, "email", m.Email, m.Name})
		}
	}
	if !content.Validate(r.Templates, recipients).Valid {
		return nil, ErrContent
	}
	return targets, nil
}

// Render only when streaming a validated target into the snapshot.
func (t Target) Render(copy content.Templates) (subject *string, body string) {
	if t.Channel == "sms" {
		return nil, content.Render(copy.SMS, t.Name)
	}
	s := content.Render(copy.Subject, t.Name)
	return &s, content.Render(copy.Body, t.Name)
}
