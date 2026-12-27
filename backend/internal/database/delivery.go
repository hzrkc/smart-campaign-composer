package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smartcampaigncomposer/internal/delivery"
)

type DeliveryStore struct{ DB *pgxpool.Pool }

var errNoQueue = errors.New("delivery database unavailable")

// Claim uses the database clock. The lock lasts only for this statement.
// An expired claim gets a new token while retaining the same provider key.
func (s DeliveryStore) Claim(ctx context.Context) (delivery.Lease, bool, error) {
	if s.DB == nil {
		return delivery.Lease{}, false, errNoQueue
	}
	var lease delivery.Lease
	err := s.DB.QueryRow(ctx, `WITH candidate AS (
        SELECT recipient_id FROM delivery_jobs
        WHERE status IN ('pending', 'processing')
          AND COALESCE(lease_until, available_at) <= statement_timestamp()
        ORDER BY COALESCE(lease_until, available_at), recipient_id
        LIMIT 1 FOR UPDATE SKIP LOCKED
    )
    UPDATE delivery_jobs j SET status='processing', lease_token=gen_random_uuid(),
        lease_until=clock_timestamp()+interval '15 seconds'
    FROM candidate c WHERE c.recipient_id=j.recipient_id
    RETURNING j.recipient_id, j.lease_token::text`).Scan(&lease.RecipientID, &lease.Token)
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.Lease{}, false, nil
	}
	return lease, err == nil, err
}

// Authorize reads only consent from the live profile. All wire fields come
// from the approved snapshot. No external work occurs before this commits.
func (s DeliveryStore) Authorize(ctx context.Context, l delivery.Lease) (delivery.Payload, bool, error) {
	if s.DB == nil {
		return delivery.Payload{}, false, errNoQueue
	}
	var p delivery.Payload
	var allowed bool
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		m := &p.Message
		err := tx.QueryRow(ctx, `SELECT j.provider_key::text, r.channel,r.destination,r.subject,r.body,
            CASE r.channel WHEN 'sms' THEN u.sms_opt_in WHEN 'email' THEN u.email_opt_in ELSE false END
            FROM delivery_jobs j JOIN campaign_recipients r ON r.id=j.recipient_id
            JOIN users u ON u.id=r.user_id
            WHERE j.recipient_id=$1 AND j.lease_token=$2 AND j.status='processing'
              AND j.lease_until>clock_timestamp() FOR UPDATE OF j NOWAIT`, l.RecipientID, l.Token).
			Scan(&p.Key, &m.Channel, &m.Destination, &m.Subject, &m.Body, &allowed)
		if errors.Is(err, pgx.ErrNoRows) {
			return delivery.ErrLeaseLost
		}
		if err != nil {
			return err
		}
		if !allowed {
			_, err = tx.Exec(ctx, `UPDATE delivery_jobs SET status='skipped_opted_out',
                lease_token=NULL,lease_until=NULL WHERE recipient_id=$1`, l.RecipientID)
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO delivery_attempts (recipient_id,lease_token)
            VALUES ($1,$2)`, l.RecipientID, l.Token)
		return err
	})
	if err != nil || !allowed {
		return delivery.Payload{}, false, err
	}
	return p, true, nil
}

// Finish preserves a late receipt on its own attempt even when a new worker
// owns the job. Only the current, unexpired lease may change the job state.
func (s DeliveryStore) Finish(ctx context.Context, l delivery.Lease, result delivery.Result) error {
	if s.DB == nil {
		return errNoQueue
	}
	tag, err := s.DB.Exec(ctx, `WITH recorded AS (
        UPDATE delivery_attempts SET finished_at=clock_timestamp(),outcome=$3,
            http_status=NULLIF($4::integer,0),provider_message_id=NULLIF($5::text,'')::uuid
        WHERE recipient_id=$1 AND lease_token=$2 AND finished_at IS NULL
        RETURNING recipient_id,lease_token,outcome
    )
    UPDATE delivery_jobs j SET status=r.outcome,lease_token=NULL,lease_until=NULL
    FROM recorded r WHERE j.recipient_id=r.recipient_id AND j.lease_token=r.lease_token
        AND j.status='processing' AND j.lease_until>clock_timestamp()`,
		l.RecipientID, l.Token, result.Outcome, result.Status, result.MessageID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return delivery.ErrLeaseLost
	}
	return nil
}
