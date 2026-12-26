// Package evaluation scores synthetic cases independently of the runtime API.
package evaluation

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"smartcampaigncomposer/internal/content"
	"smartcampaigncomposer/internal/generation"
	"smartcampaigncomposer/internal/segment"
)

//go:embed cases.json
var fixtures []byte

type Case struct {
	ID               string          `json:"id"`
	Brief            string          `json:"brief"`
	Live             bool            `json:"live"`
	Clarify          bool            `json:"clarify"`
	AllowUnknownCity bool            `json:"allow_unknown_city"`
	Segment          segment.Rule    `json:"segment"`
	SampleIDs        []int64         `json:"sample_ids"`
	Offers           Offers          `json:"offers"`
	Replay           json.RawMessage `json:"replay"`
}

func Cases() ([]Case, error) {
	var cases []Case
	d := json.NewDecoder(strings.NewReader(string(fixtures)))
	d.DisallowUnknownFields()
	if err := d.Decode(&cases); err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	for _, c := range cases {
		if c.ID == "" || seen[c.ID] || !generation.ValidBrief(c.Brief) {
			return nil, errors.New("invalid or duplicate evaluation case")
		}
		seen[c.ID] = true
		if c.Clarify {
			if c.SampleIDs != nil || c.Segment.City != "" || c.Segment.Events != nil || c.Offers != (Offers{}) {
				return nil, errors.New("clarification case cannot specify a draft")
			}
		} else if c.Segment.Validate() != nil || c.SampleIDs == nil || !slices.IsSorted(c.SampleIDs) {
			return nil, errors.New("invalid expected audience")
		}
	}
	return cases, nil
}

// A replay is a hand-written provider response, never a model-quality measurement.
type replay []byte

func (replay) Name() string { return "replay" }
func (r replay) Stream(_ context.Context, _ string, _ []string, emit func(string) error) error {
	return emit(string(r))
}

func (c Case) OfflineProvider() generation.Provider {
	if c.Replay != nil {
		return replay(c.Replay)
	}
	mock, _ := generation.NewProvider("mock", "", "")
	return mock
}

// Score checks both the requested predicates and their effect on the independently
// labeled seed users. A failed provider call cannot stand in for clarification.
func (c Case) Score(d generation.Draft, err error, ids []int64, rows []content.Recipient) []string {
	if err != nil {
		if c.Clarify && (errors.Is(err, generation.Clarify) || (c.AllowUnknownCity && errors.Is(err, generation.UnknownCity))) {
			return nil
		}
		return []string{string(generation.Code(err))}
	}
	if c.Clarify {
		return []string{"unexpected_draft"}
	}

	var issues []string
	if !sameRule(c.Segment, d.Segment) {
		issues = append(issues, "wrong_segment")
	}
	if !slices.Equal(ids, c.SampleIDs) {
		issues = append(issues, "wrong_audience")
	}
	if !content.Validate(d.Templates, rows).Valid {
		issues = append(issues, "invalid_content")
	}
	return append(issues, checkOffers(c.Offers, d.Templates)...)
}

func sameRule(want, got segment.Rule) bool {
	if got.Validate() != nil || want.City != got.City || len(want.Events) != len(got.Events) {
		return false
	}
	for _, event := range want.Events {
		if !slices.Contains(got.Events, event) {
			return false
		}
	}
	return true
}
