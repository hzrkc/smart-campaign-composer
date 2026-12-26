package segment_test

import (
	"strings"
	"testing"

	"smartcampaigncomposer/internal/segment"
)

func TestParseAndSummarize(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`{"city":"İstanbul"}`, `City is "İstanbul"`},
		{`{"events":[{"type":"view_product","operator":"exists","days":1}]}`, "has viewed a product in the last 24 hours"},
		{`{"events":[{"type":"purchase","operator":"not_exists","days":365}]}`, "has not made a purchase in the last 365 days"},
		{`{"city":"İstanbul","events":[
    {"type":"add_to_cart","operator":"exists","days":30},
    {"type":"purchase","operator":"not_exists","days":30}]}`,
			`City is "İstanbul" AND has added an item to the cart in the last 30 days AND has not made a purchase in the last 30 days`},
	} {
		rule, err := segment.Parse([]byte(tc.input))
		if err != nil || rule.Summary() != tc.want {
			t.Errorf("%s: got %q, %v", tc.input, rule.Summary(), err)
		}
	}
}

func TestRejectInvalidRules(t *testing.T) {
	for _, raw := range []string{
		"", `{}`, `null`, `[]`, `{"city":"İzmir"}{}`, `{"city":1}`, `{"city":" "}`,
		`{"city":null,"events":[{"type":"purchase","operator":"exists","days":7}]}`,
		`{"city":"","events":[{"type":"purchase","operator":"exists","days":7}]}`,
		`{"city":"Ankara","City":"İstanbul"}`, `{"city":"A","c\u0069ty":"B"}`,
		`{"city":"İstanbul","events":[]}`, `{"city":"İstanbul","events":null}`,
		`{"city":"İstanbul","events":[null]}`, `{"city":"İstanbul","or":[]}`,
		`{"city":"Ankara","sql":"SELECT 1"}`, `{"city":"Ankara","as_of":"2020-01-01"}`,
		`{"events":[{"type":"signup","operator":"exists","days":30}]}`,
		`{"events":[{"type":"purchase","operator":"after","days":30}]}`,
		`{"events":[{"type":"purchase","operator":"exists","days":7,"product_id":1}]}`,
		`{"events":[{"type":"purchase","operator":"exists","days":7,"days":5}]}`,
		`{"events":[{"type":"purchase","operator":"exists"}]}`,
		`{"events":[{"type":"purchase","days":7}]}`,
		`{"events":[{"operator":"exists","days":7}]}`,
		`{"events":[{"type":"purchase","operator":"exists","days":7},
              {"type":"purchase","operator":"exists","days":30}]}`,
		`{"events":[{"type":"purchase","operator":"exists","days":7},
              {"type":"purchase","operator":"not_exists","days":30}]}`,
		`{"events":[{"type":"purchase","operator":"not_exists","days":7},
              {"type":"purchase","operator":"exists","days":7}]}`,
	} {
		if _, err := segment.Parse([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	for _, days := range []string{"0", "-1", "366", "1.5", "null", `"7"`, "999999999999999999999"} {
		raw := `{"events":[{"type":"purchase","operator":"exists","days":` + days + `}]}`
		if _, err := segment.Parse([]byte(raw)); err == nil || !strings.Contains(err.Error(), "days") {
			t.Errorf("days=%s: %v", days, err)
		}
	}
}
