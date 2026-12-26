package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"smartcampaigncomposer/internal/approval"
	"smartcampaigncomposer/internal/content"
	"smartcampaigncomposer/internal/segment"
)

type AudienceStore struct {
	DB interface {
		QueryRow(context.Context, string, ...any) pgx.Row
		Query(context.Context, string, ...any) (pgx.Rows, error)
	}
}

// Cities is the only audience data used to build the generation prompt.
func (s AudienceStore) Cities(ctx context.Context) ([]string, error) {
	if s.DB == nil {
		return nil, errors.New("audience database unavailable")
	}
	rows, err := s.DB.Query(ctx, "SELECT DISTINCT city FROM users ORDER BY city")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// matchingUsers returns one row per user even when many events match.
// Only application-owned SQL fragments and placeholder numbers enter the query.
func matchingUsers(rule segment.Rule, asOf time.Time) (string, []any, error) {
	if err := rule.Validate(); err != nil {
		return "", nil, err
	}
	asOf = segment.NormalizeAsOf(asOf)
	if asOf.IsZero() {
		return "", nil, errors.New("segment reference time is required")
	}

	var filters []string
	var args []any
	bind := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	if rule.City != "" {
		filters = append(filters, "u.city = "+bind(rule.City))
	}
	if len(rule.Events) > 0 {
		end := bind(asOf)
		for _, c := range rule.Events {
			op := "EXISTS"
			if c.Operator == segment.NotExists {
				op = "NOT EXISTS"
			}
			event := bind(c.Type)
			start := bind(asOf.Add(-time.Duration(c.Days) * segment.Day))
			filters = append(filters, fmt.Sprintf(`%s (
        SELECT 1 FROM user_events e
        WHERE e.user_id = u.id AND e.event_type = %s
          AND e.occurred_at BETWEEN %s AND %s
    )`, op, event, start, end))
		}
	}
	query := `SELECT u.id, u.first_name, u.phone, u.email AS address,
        COALESCE(u.sms_opt_in AND u.phone ~ '[^[:space:]]', false) AS sms,
        COALESCE(u.email_opt_in AND u.email ~ '[^[:space:]]', false) AS email
    FROM users u WHERE ` + strings.Join(filters, " AND ")
	return query, args, nil
}

func (s AudienceStore) Count(ctx context.Context, rule segment.Rule, asOf time.Time) (segment.Preview, error) {
	audience, err := s.snapshot(ctx, rule, asOf)
	return audience.Preview, err
}

// One ordered statement supplies the identities, personalization inputs and
// eligible destinations used by both preview and approval.
func (s AudienceStore) snapshot(ctx context.Context, rule segment.Rule, asOf time.Time) (approval.Audience, error) {
	matches, args, err := matchingUsers(rule, asOf)
	if err != nil {
		return approval.Audience{}, err
	}
	if s.DB == nil {
		return approval.Audience{}, errors.New("audience database unavailable")
	}
	var key []byte
	if err := s.DB.QueryRow(ctx, "SELECT secret FROM audience_revision_key").Scan(&key); err != nil {
		return approval.Audience{}, err
	}
	rows, err := s.DB.Query(ctx, `SELECT id, first_name,
        CASE WHEN sms THEN phone ELSE '' END, CASE WHEN email THEN address ELSE '' END
    FROM (`+matches+`) AS audience ORDER BY id`, args...)
	if err != nil {
		return approval.Audience{}, err
	}
	members, err := pgx.CollectRows(rows, pgx.RowToStructByPos[approval.Member])
	if err != nil {
		return approval.Audience{}, err
	}
	return approval.Snapshot(rule, members, key), nil
}

// Recipients reads only the inputs for personalization, never the destinations.
func (s AudienceStore) Recipients(ctx context.Context, rule segment.Rule, asOf time.Time) ([]content.Recipient, error) {
	matches, args, err := matchingUsers(rule, asOf)
	if err != nil {
		return nil, err
	}
	if s.DB == nil {
		return nil, errors.New("audience database unavailable")
	}
	rows, err := s.DB.Query(ctx, `SELECT first_name, sms, email
    FROM (`+matches+`) AS audience WHERE sms OR email`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[content.Recipient])
}
