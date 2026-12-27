package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smartcampaigncomposer/internal/delivery"
)

type DeliveryStore struct{ DB *pgxpool.Pool }

var errNoQueue = errors.New("delivery database unavailable")

// Claim uses the database clock. The lock lasts only for this statement.
// An expired claim gets a new token while retaining the same provider key.
func (s DeliveryStore) Claim(ctx context.Context, channels delivery.Channels) (delivery.Lease, bool, error) {
	if s.DB == nil {
		return delivery.Lease{}, false, errNoQueue
	}
	var lease delivery.Lease
	err := s.DB.QueryRow(ctx, `WITH candidate AS (
        SELECT j.recipient_id,r.channel FROM delivery_jobs j
        JOIN campaign_recipients r ON r.id=j.recipient_id
        WHERE (($1::boolean AND r.channel='sms') OR ($2::boolean AND r.channel='email'))
          AND status IN ('pending', 'processing', 'retry_pending')
          AND COALESCE(lease_until, available_at) <= statement_timestamp()
        ORDER BY COALESCE(lease_until, available_at), recipient_id
        LIMIT 1 FOR UPDATE OF j SKIP LOCKED
    )
    UPDATE delivery_jobs j SET status='processing', lease_token=gen_random_uuid(),
        lease_until=clock_timestamp()+interval '15 seconds'
    FROM candidate c WHERE c.recipient_id=j.recipient_id
    RETURNING j.recipient_id, j.lease_token::text,c.channel`, channels.SMS, channels.Email).Scan(&lease.RecipientID, &lease.Token, &lease.Channel)
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.Lease{}, false, nil
	}
	return lease, err == nil, err
}

// ReturnUnsent undoes only an unsubmitted authorization of the current owner.
// Lost ownership or a committed result must leave all evidence intact.
func (s DeliveryStore) ReturnUnsent(ctx context.Context, l delivery.Lease) error {
	if s.DB == nil {
		return errNoQueue
	}
	var released bool
	err := s.DB.QueryRow(ctx, `WITH released AS (
        UPDATE delivery_jobs j SET status=CASE WHEN EXISTS (
            SELECT 1 FROM delivery_attempts a
            WHERE a.recipient_id=j.recipient_id AND a.lease_token<>j.lease_token
        ) THEN 'retry_pending' ELSE 'pending' END,
        lease_token=NULL,lease_until=NULL
        WHERE j.recipient_id=$1 AND j.status='processing' AND j.lease_token=$2 AND j.lease_until>clock_timestamp()
        RETURNING j.recipient_id
    ), unsent AS (
        DELETE FROM delivery_attempts a USING released r
        WHERE a.recipient_id=r.recipient_id AND a.lease_token=$2 AND a.finished_at IS NULL
    ) SELECT EXISTS(SELECT FROM released)`, l.RecipientID, l.Token).Scan(&released)
	if err != nil {
		return err
	}
	if !released {
		return delivery.ErrLeaseLost
	}
	return nil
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
              AND r.channel=$3 AND j.lease_until>clock_timestamp() FOR UPDATE OF j NOWAIT`, l.RecipientID, l.Token, l.Channel).
			Scan(&p.Key, &m.Channel, &m.Destination, &m.Subject, &m.Body, &allowed)
		if errors.Is(err, pgx.ErrNoRows) {
			return delivery.ErrLeaseLost
		}
		if err != nil {
			return err
		}
		history, _, err := attemptHistory(ctx, tx, l.RecipientID)
		if err != nil {
			return err
		}
		if stop := history.StopBeforeSend(allowed); stop != "" {
			allowed = false
			_, err = tx.Exec(ctx, `UPDATE delivery_jobs SET status=$2,
                lease_token=NULL,lease_until=NULL WHERE recipient_id=$1`, l.RecipientID, stop)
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

func attemptHistory(ctx context.Context, tx pgx.Tx, id int64) (delivery.History, time.Time, error) {
	var h delivery.History
	var now time.Time
	err := tx.QueryRow(ctx, `SELECT count(*),
        count(*) FILTER (WHERE http_status = ANY($2::integer[])),
        COALESCE(min(started_at), statement_timestamp()), COALESCE(bool_or(outcome='accepted'),false),
        COALESCE(bool_or(outcome='unknown'),false), clock_timestamp()
        FROM delivery_attempts WHERE recipient_id=$1`, id, delivery.ServiceStatuses()).
		Scan(&h.Count, &h.ServiceRejections, &h.FirstAttempt, &h.Accepted, &h.Uncertain, &now)
	return h, now, err
}

// Finish preserves a late receipt on its own attempt even when a new worker
// owns the job. Only the current, unexpired lease may change the job state.
func (s DeliveryStore) Finish(ctx context.Context, l delivery.Lease, result delivery.Result) error {
	if s.DB == nil {
		return errNoQueue
	}
	var current bool
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE delivery_attempts SET finished_at=clock_timestamp(),outcome=$3,
            http_status=NULLIF($4::integer,0),provider_message_id=NULLIF($5::text,'')::uuid
            WHERE recipient_id=$1 AND lease_token=$2 AND finished_at IS NULL`,
			l.RecipientID, l.Token, result.Outcome, result.Status, result.MessageID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return delivery.ErrLeaseLost
		}
		history, now, err := attemptHistory(ctx, tx, l.RecipientID)
		if err != nil {
			return err
		}
		status, due := history.Next(now, result)
		var schedule *time.Time
		if !due.IsZero() {
			schedule = &due
		}
		tag, err = tx.Exec(ctx, `UPDATE delivery_jobs SET status=$3, lease_token=NULL,lease_until=NULL,
            available_at=COALESCE($4::timestamptz,available_at)
            WHERE recipient_id=$1 AND lease_token=$2 AND status='processing' AND lease_until>clock_timestamp()`,
			l.RecipientID, l.Token, status, schedule)
		current = tag.RowsAffected() == 1
		return err
	})
	if err != nil {
		return err
	}
	if !current {
		return delivery.ErrLeaseLost
	}
	return nil
}
