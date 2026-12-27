package delivery

import (
	"errors"
	"time"

	"smartcampaigncomposer/internal/content"
)

var (
	ErrInvalidID    = errors.New("invalid campaign ID")
	ErrNotFound     = errors.New("campaign not found")
	ErrInconsistent = errors.New("inconsistent delivery totals")
)

func ValidID(id string) bool { return uuidFormat.MatchString(id) }

type Counts struct {
	Planned          int `json:"planned"`
	Pending          int `json:"pending"`
	Processing       int `json:"processing"`
	Retrying         int `json:"retry_pending"`
	Accepted         int `json:"accepted"`
	Failed           int `json:"failed"`
	Skipped          int `json:"skipped_opted_out"`
	Unknown          int `json:"unknown"`
	Attempts         int `json:"attempt_count"`
	ProviderRequests int `json:"provider_requests"`
	ProviderAccepted int `json:"provider_acceptances"`
}

func (c Counts) Terminal() int { return c.Accepted + c.Failed + c.Skipped + c.Unknown }

func (c Counts) valid() bool {
	return c.Terminal()+c.Pending+c.Processing+c.Retrying == c.Planned &&
		c.ProviderAccepted <= c.Planned && c.ProviderAccepted <= c.ProviderRequests
}

type Progress struct {
	ScheduledAt *time.Time        `json:"scheduled_at,omitempty"`
	StartsInMS  int64             `json:"starts_in_ms,omitempty"`
	ID          string            `json:"campaign_id"`
	ApprovedAt  time.Time         `json:"approved_at"`
	Summary     string            `json:"summary"`
	Matched     int               `json:"matched_users"`
	Copy        content.Templates `json:"copy"`
	SMS         Counts            `json:"sms"`
	Email       Counts            `json:"email"`
	Total       Counts            `json:"total"`
	Terminal    int               `json:"terminal"`
}

func (p *Progress) Summarize() error {
	a, b := p.SMS, p.Email
	if !a.valid() || !b.valid() || a.Planned+b.Planned == 0 || a.Planned > p.Matched || b.Planned > p.Matched {
		return ErrInconsistent
	}
	p.Total = Counts{
		Planned: a.Planned + b.Planned, Pending: a.Pending + b.Pending, Processing: a.Processing + b.Processing,
		Retrying: a.Retrying + b.Retrying, Accepted: a.Accepted + b.Accepted, Failed: a.Failed + b.Failed,
		Skipped: a.Skipped + b.Skipped, Unknown: a.Unknown + b.Unknown, Attempts: a.Attempts + b.Attempts,
		ProviderRequests: a.ProviderRequests + b.ProviderRequests, ProviderAccepted: a.ProviderAccepted + b.ProviderAccepted,
	}
	p.Terminal = p.Total.Terminal()
	return nil
}

type Metrics struct {
	Campaigns int `json:"campaigns"`
	Jobs      int `json:"jobs"`
	Active    int `json:"active_jobs"`
	Attempts  int `json:"worker_attempts"`
	Retries   int `json:"retry_pending"`
	Failed    int `json:"failed"`
	Unknown   int `json:"unknown"`
}
