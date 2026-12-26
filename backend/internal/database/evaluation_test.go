package database

import (
	"context"
	"errors"
	"flag"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"smartcampaigncomposer/internal/content"
	"smartcampaigncomposer/internal/evaluation"
	"smartcampaigncomposer/internal/generation"
	"smartcampaigncomposer/internal/segment"
)

// A key in the environment must never be enough to opt tests into paid requests.
var liveEval = flag.Bool("live-eval", false, "run the explicit Claude smoke subset")

func liveProvider(key, model string) (generation.Provider, string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, "", errors.New("ANTHROPIC_API_KEY is required for eval-live")
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = generation.DefaultModel
	}
	if strings.Contains(model, key) || strings.ContainsAny(model, "\r\n") {
		return nil, "", errors.New("invalid ANTHROPIC_MODEL")
	}
	p, err := generation.NewProvider("claude", key, model)
	return p, model, err
}

func TestLiveProviderConfiguration(t *testing.T) {
	const secret = "test-only-credential"
	for _, tc := range []struct{ key, model, want string }{
		{" ", "", ""}, {secret, "", "claude-sonnet-4-6"}, {secret, "custom", "custom"}, {secret, "prefix-" + secret, ""},
	} {
		p, model, err := liveProvider(tc.key, tc.model)
		if (err != nil && strings.Contains(err.Error(), secret)) || strings.Contains(model, secret) {
			t.Fatal("credential reached report metadata")
		}
		if tc.want == "" {
			if p != nil || err == nil {
				t.Fatal("unsafe live configuration accepted")
			}
		} else if err != nil || p == nil || p.Name() != "claude" || model != tc.want {
			t.Fatal("incorrect live model selection")
		}
	}
}

// Exercise Go's actual subtest filter. A filtered t.Run returns true without
// invoking its callback, so the report must count only callbacks that ran.
func TestFilteredEvaluationReport(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires the PostgreSQL test service")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), binary, "-test.v", "-test.run=^TestCampaignEvaluations$/^replay$/^ankara-amount$")
	cmd.Env = []string{"TEST_DATABASE_URL=" + url}
	output, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "passed=1 attempted=1\n") {
		t.Fatalf("filtered run must report one case, exit error %v", err)
	}
}

func TestCampaignEvaluations(t *testing.T) {
	cases, err := evaluation.Cases()
	if err != nil {
		t.Fatal(err)
	}
	var live generation.Provider
	model := "offline"
	if *liveEval {
		live, model, err = liveProvider(os.Getenv("ANTHROPIC_API_KEY"), os.Getenv("ANTHROPIC_MODEL"))
		if err != nil {
			t.Fatal(err)
		}
		if os.Getenv("TEST_DATABASE_URL") == "" {
			t.Fatal("eval-live requires the dedicated test database")
		}
	}

	db, url := testDatabase(t)
	if err := Setup(t.Context(), url); err != nil {
		t.Fatal(err)
	}
	var anchor time.Time
	if err := db.QueryRow(t.Context(), "SELECT seeded_at FROM seed_runs WHERE name='demo-v1'").Scan(&anchor); err != nil {
		t.Fatal(err)
	}
	store := AudienceStore{DB: db}
	t.Logf("utc=%s model=%s prompt=%s", time.Now().UTC().Format(time.RFC3339), model, generation.PromptVersion())
	passed, total := 0, 0
	for _, tc := range cases {
		provider := live
		if provider == nil {
			provider = tc.OfflineProvider()
		} else if !tc.Live {
			continue
		}
		var generationErr error
		t.Run(provider.Name()+"/"+tc.ID, func(t *testing.T) {
			total++
			generationErr = runEvalCase(t, tc, provider, store, anchor)
			if !t.Failed() {
				passed++
			}
		})
		if live != nil && generationErr != nil {
			switch generation.Code(generationErr) {
			case generation.Unauthorized, generation.RateLimited, generation.ProviderError, generation.TimedOut, generation.Unavailable, generation.Interrupted:
				t.Log("stopping smoke run after an infrastructure failure")
				t.Logf("passed=%d attempted=%d", passed, total)
				return
			}
		}
	}
	if total == 0 {
		t.Fatal("no evaluation cases selected")
	}
	t.Logf("passed=%d attempted=%d", passed, total)
}

func runEvalCase(t *testing.T, tc evaluation.Case, provider generation.Provider, store AudienceStore, anchor time.Time) error {
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	// Pin both M4 validation and the independent sample query to the same instant.
	var recipients []content.Recipient
	service := generation.Service{
		Provider: provider, Cities: store.Cities,
		Recipients: func(ctx context.Context, rule segment.Rule, _ time.Time) ([]content.Recipient, error) {
			rows, err := store.Recipients(ctx, rule, anchor)
			recipients = rows
			return rows, err
		},
	}
	draft, err := service.Generate(ctx, tc.Brief, func(string) error { return nil })
	var ids []int64
	if err == nil && !tc.Clarify {
		query, args, buildErr := matchingUsers(draft.Segment, anchor)
		if buildErr != nil {
			t.Fatal("invalid generated rule")
		}
		rows, queryErr := store.DB.Query(ctx, "SELECT id FROM ("+query+") AS matched WHERE id<=12 ORDER BY id", args...)
		if queryErr != nil {
			t.Fatal("sample query failed")
		}
		ids, queryErr = pgx.CollectRows(rows, pgx.RowTo[int64])
		if queryErr != nil {
			t.Fatal("sample scan failed")
		}
	}
	// Never print raw model output, request text, headers or provider errors.
	if issues := tc.Score(draft, err, ids, recipients); len(issues) > 0 {
		t.Errorf("failed checks: %s", strings.Join(issues, ", "))
	}
	return err
}
