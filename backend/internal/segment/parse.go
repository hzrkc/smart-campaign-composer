package segment

import (
	"encoding/json"
	"errors"
	"fmt"

	"smartcampaigncomposer/internal/strictjson"
)

// Parse accepts one rule. Never discard a malformed filter and widen the audience.
func Parse(raw []byte) (Rule, error) {
	return ParseWithCity(raw, nil)
}

// ParseWithCity lets generation resolve a model-supplied city before validation.
// A missing city bypasses resolution. An explicit city can never disappear.
func ParseWithCity(raw []byte, resolve func(string) (string, error)) (Rule, error) {
	var city *string
	var events []json.RawMessage
	if err := strictjson.DecodeFields(raw, map[string]any{"city": &city, "events": &events}); err != nil {
		return Rule{}, err
	}
	var rule Rule
	if city != nil {
		if resolve != nil {
			value, err := resolve(*city)
			if err != nil {
				return Rule{}, err
			}
			city = &value
		}
		if *city == "" {
			return Rule{}, errors.New("city cannot be empty")
		}
		rule.City = *city
	}
	if events != nil && len(events) == 0 {
		return Rule{}, errors.New("events cannot be empty")
	}
	for i, item := range events {
		var c Condition
		if err := strictjson.DecodeFields(item, map[string]any{
			"type": &c.Type, "operator": &c.Operator, "days": &c.Days,
		}); err != nil {
			return Rule{}, fmt.Errorf("events[%d]: %w", i, err)
		}
		rule.Events = append(rule.Events, c)
	}
	if err := rule.Validate(); err != nil {
		return Rule{}, err
	}
	return rule, nil
}
