package segment

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"
)

// Parse accepts one rule. Never discard a malformed filter and widen the audience.
func Parse(raw []byte) (Rule, error) {
	if !utf8.Valid(raw) || !json.Valid(raw) {
		return Rule{}, errors.New("expected one valid JSON object")
	}
	var city *string
	var events []json.RawMessage
	if err := decodeFields(raw, map[string]any{"city": &city, "events": &events}); err != nil {
		return Rule{}, err
	}
	var rule Rule
	if city != nil {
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
		if err := decodeFields(item, map[string]any{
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

// Standard struct decoding accepts duplicate and case-insensitive keys.
// Consume each exact field once, including keys written with escapes.
func decodeFields(raw []byte, fields map[string]any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return errors.New("expected a JSON object")
	}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		name := key.(string)
		target, ok := fields[name]
		if !ok {
			return fmt.Errorf("unsupported or repeated field %q", name)
		}
		delete(fields, name)
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		if string(value) == "null" || json.Unmarshal(value, target) != nil {
			return fmt.Errorf("invalid value for %q", name)
		}
	}
	return nil
}
