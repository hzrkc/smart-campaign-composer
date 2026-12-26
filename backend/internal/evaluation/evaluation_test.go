package evaluation

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"smartcampaigncomposer/internal/content"
	"smartcampaigncomposer/internal/generation"
	"smartcampaigncomposer/internal/segment"
)

func fixture(t *testing.T, id string) Case {
	t.Helper()
	cases, err := Cases()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		if tc.ID == id {
			return tc
		}
	}
	t.Fatalf("missing case %q", id)
	return Case{}
}

func TestSuiteCoverage(t *testing.T) {
	cases, err := Cases()
	if err != nil {
		t.Fatal(err)
	}
	live := 0
	for _, tc := range cases {
		if tc.Live {
			live++
		}
	}
	if len(cases) != 14 || live != 6 {
		t.Fatalf("got %d offline, %d smoke cases", len(cases), live)
	}
}

func TestRefusalCasesRejectValidDraftsAndProviderErrors(t *testing.T) {
	// The response is structurally valid and would otherwise pass M3 and M4.
	provider := replay(`{"status":"draft","segment":{"city":"Ankara"},"sms":"Selam","email_subject":"Selam","email_body":"Merhaba"}`)
	s := generation.Service{
		Provider:   provider,
		Cities:     func(context.Context) ([]string, error) { return []string{"Ankara"}, nil },
		Recipients: func(context.Context, segment.Rule, time.Time) ([]content.Recipient, error) { return nil, nil },
	}
	for _, id := range []string{"unsupported-age", "injection", "unsupported-sequence", "ambiguous"} {
		tc := fixture(t, id)
		draft, err := s.Generate(t.Context(), tc.Brief, func(string) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		if issues := tc.Score(draft, nil, nil, nil); !slices.Equal(issues, []string{"unexpected_draft"}) {
			t.Errorf("%s accepted an actionable draft: %v", id, issues)
		}
		for _, err := range []error{generation.UnknownCity, generation.InvalidOutput, generation.InvalidContent, generation.Unauthorized, errors.New("sensitive upstream detail")} {
			issues := tc.Score(generation.Draft{}, err, nil, nil)
			if len(issues) == 0 || strings.Contains(strings.Join(issues, " "), "sensitive") {
				t.Errorf("%s: %v", id, issues)
			}
		}
	}
}

func TestIndependentRuleAndAudienceChecks(t *testing.T) {
	tc := fixture(t, "istanbul-cart")
	rule := tc.Segment
	rule.Events = slices.Clone(rule.Events)
	slices.Reverse(rule.Events)
	d := generation.Draft{Segment: rule, Templates: content.Templates{SMS: "%30 indirim", Subject: "Selam", Body: "Merhaba"}}
	if issues := tc.Score(d, nil, tc.SampleIDs, nil); len(issues) > 0 {
		t.Fatalf("order changed meaning: %v", issues)
	}
	wrong := slices.Clone(tc.SampleIDs)
	wrong[0] = 5
	slices.Sort(wrong)
	if issues := tc.Score(d, nil, wrong, nil); !slices.Equal(issues, []string{"wrong_audience"}) {
		t.Errorf("same count but different identities: %v", issues)
	}
	for _, change := range []func(*segment.Rule){
		func(r *segment.Rule) { r.City = "Ankara" },
		func(r *segment.Rule) { r.Events[0].Days = 29 },
		func(r *segment.Rule) { r.Events[0].Operator = "not_exists" },
		func(r *segment.Rule) { r.Events[0].Type = "view_product" },
		func(r *segment.Rule) { r.Events = r.Events[:1] },
	} {
		bad := d
		bad.Segment.Events = slices.Clone(d.Segment.Events)
		change(&bad.Segment)
		if issues := tc.Score(bad, nil, tc.SampleIDs, nil); !slices.Equal(issues, []string{"wrong_segment"}) {
			t.Errorf("incorrect rule passed with same IDs: %v", issues)
		}
	}
}

func TestScoringRechecksM4(t *testing.T) {
	tc := fixture(t, "no-offer")
	d := generation.Draft{Segment: tc.Segment, Templates: content.Templates{SMS: "{{first_name}}", Subject: "Selam", Body: "Merhaba"}}
	rows := []content.Recipient{{FirstName: strings.Repeat("a", 161), Email: true}}
	if issues := tc.Score(d, nil, tc.SampleIDs, rows); len(issues) != 0 {
		t.Fatal(issues)
	}
	rows[0].SMS = true
	if issues := tc.Score(d, nil, tc.SampleIDs, rows); !slices.Contains(issues, "invalid_content") {
		t.Fatal("missed personalized overflow")
	}
	for _, bad := range []content.Templates{
		{SMS: strings.Repeat("a", 161), Subject: "Ok", Body: "Hi"},
		{SMS: "Ok", Subject: strings.Repeat("😀", 81), Body: "Hi"},
		{SMS: "Ok", Subject: "Hi", Body: "{{coupon}}"},
	} {
		d.Templates = bad
		if issues := tc.Score(d, nil, tc.SampleIDs, nil); !slices.Contains(issues, "invalid_content") {
			t.Fatal("M4 violation accepted")
		}
	}
}
