package database

import (
	"context"
	"errors"

	"smartcampaigncomposer/internal/delivery"
	"smartcampaigncomposer/internal/segment"
)

// Aggregate each source at job granularity first. Joining raw attempts from
// both sides would multiply counts on retry. One statement gives one snapshot.
const progressSQL = `WITH jobs AS (
    SELECT r.channel, j.status, k.accepted_at,
        (SELECT count(*) FROM delivery_attempts a WHERE a.recipient_id=j.recipient_id) AS attempts,
        (SELECT count(*) FROM mock_provider_attempts m WHERE m.key_hash=k.key_hash) AS requests
    FROM campaign_recipients r
    JOIN delivery_jobs j ON j.recipient_id=r.id
    LEFT JOIN mock_provider_keys k ON k.key_hash=sha256(convert_to(j.provider_key::text,'UTF8'))
    WHERE r.campaign_id=$1
), stats AS (
    SELECT channel,
        count(*) FILTER (WHERE status='pending') AS pending,
        count(*) FILTER (WHERE status='processing') AS processing,
        count(*) FILTER (WHERE status='retry_pending') AS retrying,
        count(*) FILTER (WHERE status='accepted') AS accepted,
        count(*) FILTER (WHERE status='failed') AS failed,
        count(*) FILTER (WHERE status='skipped_opted_out') AS skipped,
        count(*) FILTER (WHERE status='unknown') AS unknown,
        sum(attempts)::bigint AS attempts, sum(requests)::bigint AS requests,
        count(accepted_at) AS confirmations
    FROM jobs GROUP BY channel
)
SELECT c.approved_at,c.scheduled_at,
    GREATEST(0, ceil(extract(epoch FROM (c.scheduled_at - statement_timestamp())) * 1000))::bigint,
    c.segment,c.matched_users,c.sms,c.email_subject,c.email_body,
    target.channel,target.planned,COALESCE(s.pending,0),COALESCE(s.processing,0),
    COALESCE(s.retrying,0),COALESCE(s.accepted,0),COALESCE(s.failed,0),COALESCE(s.skipped,0),
    COALESCE(s.unknown,0),COALESCE(s.attempts,0),COALESCE(s.requests,0),COALESCE(s.confirmations,0)
FROM campaigns c
CROSS JOIN LATERAL (VALUES ('sms',c.sms_reachable),('email',c.email_reachable)) target(channel,planned)
LEFT JOIN stats s ON s.channel=target.channel
WHERE c.id=$1`

func (s DeliveryStore) Progress(ctx context.Context, id string) (delivery.Progress, error) {
	var empty delivery.Progress
	if !delivery.ValidID(id) {
		return empty, delivery.ErrInvalidID
	}
	if s.DB == nil {
		return empty, errNoQueue
	}
	rows, err := s.DB.Query(ctx, progressSQL, id)
	if err != nil {
		return empty, err
	}
	defer rows.Close()
	p := delivery.Progress{ID: id}
	var rule segment.Rule
	n := 0
	for rows.Next() {
		var channel string
		var c delivery.Counts
		err = rows.Scan(&p.ApprovedAt, &p.ScheduledAt, &p.StartsInMS, &rule, &p.Matched, &p.Copy.SMS, &p.Copy.Subject, &p.Copy.Body,
			&channel, &c.Planned, &c.Pending, &c.Processing, &c.Retrying, &c.Accepted, &c.Failed, &c.Skipped,
			&c.Unknown, &c.Attempts, &c.ProviderRequests, &c.ProviderAccepted)
		if err != nil {
			return empty, err
		}
		if channel == "sms" {
			p.SMS = c
		} else {
			p.Email = c
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return empty, err
	}
	if n == 0 {
		return empty, delivery.ErrNotFound
	}
	if n != 2 || rule.Validate() != nil || p.Summarize() != nil {
		return empty, delivery.ErrInconsistent
	}
	p.ApprovedAt = p.ApprovedAt.UTC()
	if p.ScheduledAt != nil {
		utc := p.ScheduledAt.UTC()
		p.ScheduledAt = &utc
	}
	p.Summary = rule.Summary()
	return p, nil
}

func (s DeliveryStore) Metrics(ctx context.Context) (delivery.Metrics, error) {
	var m delivery.Metrics
	if s.DB == nil {
		return m, errNoQueue
	}
	err := s.DB.QueryRow(ctx, `SELECT (SELECT count(*) FROM campaigns),count(*),
        count(*) FILTER (WHERE status IN ('pending','processing','retry_pending')),
        (SELECT count(*) FROM delivery_attempts),count(*) FILTER (WHERE status='retry_pending'),
        count(*) FILTER (WHERE status='failed'),count(*) FILTER (WHERE status='unknown')
        FROM delivery_jobs`).Scan(&m.Campaigns, &m.Jobs, &m.Active, &m.Attempts, &m.Retries, &m.Failed, &m.Unknown)
	return m, err
}

func (s DeliveryStore) Beat(ctx context.Context) error {
	if s.DB == nil {
		return errNoQueue
	}
	_, err := s.DB.Exec(ctx, `INSERT INTO worker_heartbeat(last_seen) VALUES (clock_timestamp())
        ON CONFLICT (singleton) DO UPDATE SET last_seen=clock_timestamp()`)
	return err
}

func (s DeliveryStore) CheckWorker(ctx context.Context) error {
	if s.DB == nil {
		return errNoQueue
	}
	var recent bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT FROM worker_heartbeat
        WHERE last_seen > statement_timestamp() - interval '15 seconds')`).Scan(&recent)
	if err != nil {
		return err
	}
	if !recent {
		return errors.New("no recent worker heartbeat")
	}
	return nil
}
