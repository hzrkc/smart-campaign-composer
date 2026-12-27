-- Refuse a downgrade that would erase delivery evidence or requeue a completed job.
DO $$
BEGIN
    IF EXISTS (SELECT FROM delivery_jobs WHERE status <> 'pending')
       OR EXISTS (SELECT FROM delivery_attempts) THEN
        RAISE EXCEPTION 'cannot downgrade after dispatch has started';
    END IF;
END $$;
DROP TABLE delivery_attempts;
DROP INDEX delivery_jobs_due_idx;
CREATE INDEX delivery_jobs_due_idx ON delivery_jobs (available_at, recipient_id);
ALTER TABLE delivery_jobs
    DROP CONSTRAINT delivery_jobs_status_check,
    DROP CONSTRAINT delivery_jobs_lease_check,
    DROP COLUMN provider_key,
    DROP COLUMN lease_token,
    DROP COLUMN lease_until,
    ADD CONSTRAINT delivery_jobs_status_check CHECK (status = 'pending');
