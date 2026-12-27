DROP INDEX delivery_jobs_due_idx;
CREATE INDEX delivery_jobs_due_idx ON delivery_jobs (COALESCE(lease_until, available_at), recipient_id)
    WHERE status IN ('pending', 'processing', 'retry_pending');

-- Pre-retry workers parked uncertain outcomes until scheduling was available.
UPDATE delivery_jobs SET status='retry_pending'
WHERE status='unknown';
