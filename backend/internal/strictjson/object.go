package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"
)

// DecodeFields consumes exact keys once, including keys written with escapes.
// On success, fields contains only the keys absent from the input.
func DecodeFields(raw []byte, fields map[string]any) error {
	if !utf8.Valid(raw) || !json.Valid(raw) {
		return errors.New("expected one valid JSON object")
	}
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
