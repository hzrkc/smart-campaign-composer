package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"smartcampaigncomposer/internal/approval"
)

type CampaignStore struct {
	DB interface {
		Begin(context.Context) (pgx.Tx, error)
	}
}

func (s CampaignStore) Approve(ctx context.Context, input approval.Request) (approval.Receipt, error) {
	r, err := input.Normalize()
	if err != nil {
		return approval.Receipt{}, err
	}
	if s.DB == nil {
		return approval.Receipt{}, errors.New("campaign database unavailable")
	}
	var receipt approval.Receipt
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var err error
		receipt, err = reserveCampaign(ctx, tx, r)
		if err != nil || receipt.Replay {
			return err
		}
		if err := r.ValidateSchedule(receipt.ApprovedAt); err != nil {
			return err
		}
		audience, err := (AudienceStore{DB: tx}).snapshot(ctx, r.Rule, receipt.ApprovedAt)
		if err != nil {
			return err
		}
		targets, err := audience.Plan(r)
		if err != nil {
			return err
		}
		receipt.Reach = audience.Preview.Reach
		receipt.Total = receipt.PlannedMessages()
		return persistPlan(ctx, tx, receipt, r, targets)
	})
	if err != nil {
		return approval.Receipt{}, err
	}
	return receipt, nil
}

// The unique key serializes competing requests. Under READ COMMITTED the next
// statement sees the winning commit, even when the insert had to wait for it.
func reserveCampaign(ctx context.Context, tx pgx.Tx, r approval.Request) (approval.Receipt, error) {
	rule, err := json.Marshal(r.Rule)
	if err != nil {
		return approval.Receipt{}, err
	}
	args := []any{r.Key, r.Revision, rule, r.SMS, r.Subject, r.Body}
	var result approval.Receipt
	err = tx.QueryRow(ctx, `INSERT INTO campaigns
        (idempotency_key, audience_revision, segment, sms, email_subject, email_body)
        VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (idempotency_key) DO NOTHING
        RETURNING id::text, approved_at`, args...).Scan(&result.ID, &result.ApprovedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		var same bool
		err = tx.QueryRow(ctx, `SELECT id::text, approved_at, matched_users, sms_reachable, email_reachable,
            audience_revision = $2 AND segment = $3::jsonb AND sms = $4 AND email_subject = $5 AND email_body = $6
            AND scheduled_at IS NOT DISTINCT FROM $7::timestamptz
            FROM campaigns WHERE idempotency_key = $1`, append(args, r.ScheduledAt)...).Scan(
			&result.ID, &result.ApprovedAt, &result.Matched, &result.SMS, &result.Email, &same)
		if err == nil && !same {
			return approval.Receipt{}, approval.ErrConflict
		}
		result.Replay = true
		result.Total = result.PlannedMessages()
	}
	result.ScheduledAt = r.ScheduledAt
	result.ApprovedAt = result.ApprovedAt.UTC()
	return result, err
}

func persistPlan(ctx context.Context, tx pgx.Tx, receipt approval.Receipt, r approval.Request, targets []approval.Target) error {
	_, err := tx.Exec(ctx, `UPDATE campaigns SET matched_users = $2, sms_reachable = $3,
        email_reachable = $4, scheduled_at = $5 WHERE id = $1`, receipt.ID, receipt.Matched, receipt.SMS, receipt.Email, receipt.ScheduledAt)
	if err != nil {
		return err
	}
	// Stream personalized messages directly into COPY instead of retaining all bodies.
	var id pgtype.UUID
	if err := id.Scan(receipt.ID); err != nil {
		return err
	}
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"campaign_recipients"},
		[]string{"campaign_id", "user_id", "channel", "destination", "subject", "body"},
		pgx.CopyFromSlice(len(targets), func(i int) ([]any, error) {
			t := targets[i]
			subject, body := t.Render(r.Templates)
			return []any{id, t.UserID, t.Channel, t.Destination, subject, body}, nil
		}))
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO delivery_jobs (recipient_id, available_at)
        SELECT r.id, COALESCE(c.scheduled_at, c.approved_at)
        FROM campaign_recipients r JOIN campaigns c ON c.id = r.campaign_id WHERE c.id = $1`, receipt.ID)
	if err != nil {
		return err
	}
	if n != int64(receipt.Total) || tag.RowsAffected() != n {
		return errors.New("incomplete delivery plan")
	}
	return nil
}
