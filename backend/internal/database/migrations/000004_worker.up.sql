ALTER TABLE delivery_jobs
    DROP CONSTRAINT delivery_jobs_status_check,
    ADD COLUMN provider_key uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    ADD COLUMN lease_token uuid,
    ADD COLUMN lease_until timestamptz,
    ADD CONSTRAINT delivery_jobs_status_check CHECK (status IN (
        'pending', 'processing', 'accepted', 'failed', 'skipped_opted_out', 'retry_pending', 'unknown'
    )),
    ADD CONSTRAINT delivery_jobs_lease_check CHECK (
        (status = 'processing' AND lease_token IS NOT NULL AND lease_until IS NOT NULL) OR
        (status <> 'processing' AND lease_token IS NULL AND lease_until IS NULL)
    );

DROP INDEX delivery_jobs_due_idx;
CREATE INDEX delivery_jobs_due_idx ON delivery_jobs (COALESCE(lease_until, available_at), recipient_id)
    WHERE status IN ('pending', 'processing');

-- A started attempt is uncertain until a response is recorded. It is not
-- proof that a request reached the provider.
CREATE TABLE delivery_attempts (
    lease_token uuid PRIMARY KEY,
    recipient_id bigint NOT NULL REFERENCES delivery_jobs (recipient_id),
    started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    finished_at timestamptz,
    outcome text NOT NULL DEFAULT 'unknown'
        CHECK (outcome IN ('accepted', 'failed', 'retry_pending', 'unknown')),
    http_status integer CHECK (http_status BETWEEN 100 AND 599),
    provider_message_id uuid,
    CHECK ((outcome = 'accepted') = (provider_message_id IS NOT NULL)),
    CHECK (outcome <> 'accepted' OR (http_status IS NOT NULL AND http_status IN (200, 202))),
    CHECK (finished_at IS NOT NULL OR (outcome = 'unknown' AND http_status IS NULL))
);
CREATE INDEX delivery_attempts_job_idx ON delivery_attempts (recipient_id, started_at);
