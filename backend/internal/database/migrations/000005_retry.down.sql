DROP INDEX delivery_jobs_due_idx;
CREATE INDEX delivery_jobs_due_idx ON delivery_jobs (COALESCE(lease_until, available_at), recipient_id)
    WHERE status IN ('pending', 'processing');
