package segment

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

type Rule struct {
	City   string      `json:"city,omitempty"`
	Events []Condition `json:"events,omitempty"`
}

type Condition struct {
	Type     string `json:"type"`
	Operator string `json:"operator"`
	Days     int    `json:"days"`
}

const (
	Exists    = "exists"
	NotExists = "not_exists"
	Day       = 24 * time.Hour
	maxDays   = 365
)

// NormalizeAsOf keeps the reported instant and both SQL bounds at PostgreSQL precision.
func NormalizeAsOf(at time.Time) time.Time {
	return at.UTC().Truncate(time.Microsecond)
}

var actions = map[string]string{
	"view_product": "viewed a product",
	"add_to_cart":  "added an item to the cart",
	"purchase":     "made a purchase",
}

// Validate also protects the query builder against rules constructed in Go.
func (r Rule) Validate() error {
	if r.City == "" && len(r.Events) == 0 {
		return errors.New("provide a city or at least one event condition")
	}
	if strings.TrimSpace(r.City) != r.City || strings.IndexFunc(r.City, unicode.IsControl) >= 0 {
		return errors.New("city must be a trimmed name without control characters")
	}
	for i, c := range r.Events {
		if _, ok := actions[c.Type]; !ok {
			return fmt.Errorf("events[%d].type must be view_product, add_to_cart or purchase", i)
		}
		if c.Operator != Exists && c.Operator != NotExists {
			return fmt.Errorf("events[%d].operator must be exists or not_exists", i)
		}
		if c.Days < 1 || c.Days > maxDays {
			return fmt.Errorf("events[%d].days must be an integer between 1 and %d", i, maxDays)
		}
		for _, prior := range r.Events[:i] {
			if prior.Type != c.Type {
				continue
			}
			if prior.Operator == c.Operator {
				return fmt.Errorf("events[%d] repeats a condition for %s", i, c.Type)
			}
			// A purchase in 30 days but none in 7 is possible. The reverse is not.
			present, absent := prior, c
			if present.Operator == NotExists {
				present, absent = absent, present
			}
			if present.Days <= absent.Days {
				return fmt.Errorf("conflicting time windows for %s", c.Type)
			}
		}
	}
	return nil
}

func (r Rule) Summary() string {
	var parts []string
	if r.City != "" {
		parts = append(parts, fmt.Sprintf("City is %q", r.City))
	}
	for _, c := range r.Events {
		verb := "has"
		if c.Operator == NotExists {
			verb = "has not"
		}
		window := fmt.Sprintf("%d days", c.Days)
		if c.Days == 1 {
			window = "24 hours"
		}
		parts = append(parts, fmt.Sprintf("%s %s in the last %s", verb, actions[c.Type], window))
	}
	return strings.Join(parts, " AND ")
}

type Reach struct {
	Matched int `json:"matched_users"`
	SMS     int `json:"sms_reachable"`
	Email   int `json:"email_reachable"`
}

// PlannedMessages counts a user reachable on both channels twice.
func (r Reach) PlannedMessages() int {
	return r.SMS + r.Email
}

type Preview struct {
	Reach
	Revision string `json:"audience_revision"`
}
