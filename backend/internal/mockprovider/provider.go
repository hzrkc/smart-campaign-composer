// Package mockprovider models provider decisions independently of delivery jobs.
package mockprovider

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"smartcampaigncomposer/internal/content"
)

type Outcome string

const (
	Accepted    Outcome = "accepted"
	Disconnect  Outcome = "disconnect"
	Replay      Outcome = "replay"
	Conflict    Outcome = "conflict"
	Temporary   Outcome = "temporary"
	Permanent   Outcome = "permanent"
	RateSeconds Outcome = "rate_seconds"
	RateDate    Outcome = "rate_date"
)

type Config struct {
	first Outcome
	Delay time.Duration
}

func Configure(scenario, millis string) (Config, error) {
	first := Outcome(scenario)
	switch first {
	case "", "success":
		first = Accepted
	case Temporary, Permanent, RateSeconds, RateDate, Disconnect:
	default:
		return Config{}, errors.New("invalid MOCK_PROVIDER_SCENARIO")
	}
	delay, err := strconv.Atoi(millis)
	if err != nil || delay < 0 || delay > 30000 {
		return Config{}, errors.New("MOCK_PROVIDER_DELAY_MS must be between 0 and 30000")
	}
	return Config{first, time.Duration(delay) * time.Millisecond}, nil
}

// An accepted key always replays, even across a restart with a new scenario.
func (c Config) Decide(fresh, same, accepted bool) Outcome {
	switch {
	case !same:
		return Conflict
	case accepted:
		return Replay
	case fresh || c.first == Permanent:
		return c.first
	default:
		return Accepted
	}
}

var ErrInvalid = errors.New("invalid provider request")
var keyFormat = regexp.MustCompile("^[A-Za-z0-9._:-]{1,128}$")

type Message struct {
	Channel     string  `json:"channel"`
	Destination string  `json:"destination"`
	Subject     *string `json:"subject,omitempty"`
	Body        string  `json:"body"`
}

type Attempt struct {
	Key        string
	ReceivedAt time.Time
	Message    Message
}

type Result struct {
	Outcome   Outcome
	MessageID string
}

// Hash the decoded fields in fixed order. JSON formatting is irrelevant, but
// changes to the actual destination or rendered text must never be hidden.
func (a Attempt) Fingerprints() (key, payload [32]byte, err error) {
	m := a.Message
	if !keyFormat.MatchString(a.Key) || a.ReceivedAt.IsZero() ||
		!utf8.ValidString(m.Destination) || strings.TrimSpace(m.Destination) == "" ||
		strings.IndexFunc(m.Destination, unicode.IsControl) >= 0 ||
		!content.ValidRendered(m.Channel, m.Subject, m.Body) {
		return key, payload, ErrInvalid
	}
	data, err := json.Marshal(m)
	if err != nil {
		return key, payload, err
	}
	return sha256.Sum256([]byte(a.Key)), sha256.Sum256(data), nil
}
