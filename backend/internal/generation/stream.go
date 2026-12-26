package generation

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

type streamEvent struct {
	Type  string `json:"type"`
	Index *int   `json:"index"`
	Block struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content_block"`
	Delta struct {
		Type       string  `json:"type"`
		Text       *string `json:"text"`
		StopReason string  `json:"stop_reason"`
	} `json:"delta"`
}

// Only a complete, normally terminated text block can yield a draft.
// The SSE framing is independent of HTTP chunk and JSON token boundaries.
func readStream(body io.Reader, emit func(string) error) error {
	scanner := bufio.NewScanner(io.LimitReader(body, 1<<20))
	scanner.Buffer(nil, 128<<10)
	var event string
	var data []string
	const (
		initial = iota
		started
		writing
		closed
		finished
	)
	state := initial
	for scanner.Scan() {
		line := scanner.Text()
		if line != "" {
			key, value, _ := strings.Cut(line, ":")
			value = strings.TrimPrefix(value, " ")
			switch key {
			case "event":
				event = value
			case "data":
				data = append(data, value)
			}
			continue
		}
		if len(data) == 0 {
			event = ""
			continue
		}
		var e streamEvent
		raw := strings.Join(data, "\n")
		if !utf8.ValidString(raw) || json.Unmarshal([]byte(raw), &e) != nil || e.Type == "" || (event != "" && event != e.Type) {
			return Interrupted
		}
		event, data = "", nil
		first := e.Index != nil && *e.Index == 0
		switch e.Type {
		case "message_start":
			if state != initial {
				return Interrupted
			}
			state = started
		case "content_block_start":
			if state != started || !first || e.Block.Type != "text" || e.Block.Text != "" {
				return Interrupted
			}
			state = writing
		case "content_block_delta":
			if state != writing || !first || e.Delta.Type != "text_delta" || e.Delta.Text == nil {
				return Interrupted
			}
			if err := emit(*e.Delta.Text); err != nil {
				return err
			}
		case "content_block_stop":
			if state != writing || !first {
				return Interrupted
			}
			state = closed
		case "message_delta":
			if state != closed || e.Delta.StopReason != "end_turn" {
				return Interrupted
			}
			state = finished
		case "message_stop":
			if state != finished {
				return Interrupted
			}
			return nil
		case "error":
			return ProviderError
		default:
			// Pings and new informational events cannot advance the state.
		}
	}
	if errors.Is(scanner.Err(), context.DeadlineExceeded) {
		return TimedOut
	}
	return Interrupted
}
