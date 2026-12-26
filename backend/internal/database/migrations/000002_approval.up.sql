-- Shared by all API processes. Only an opaque revision leaves the API.
CREATE TABLE audience_revision_key (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    secret bytea NOT NULL CHECK (octet_length(secret) = 32)
);
INSERT INTO audience_revision_key (secret)
VALUES (uuid_send(gen_random_uuid()) || uuid_send(gen_random_uuid()));

CREATE TABLE campaigns (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key uuid NOT NULL UNIQUE,
    audience_revision text NOT NULL CHECK (audience_revision ~ '^[0-9a-f]{64}$'),
    segment jsonb NOT NULL CHECK (jsonb_typeof(segment) = 'object'),
    sms text NOT NULL CHECK (char_length(sms) BETWEEN 1 AND 160),
    email_subject text NOT NULL CHECK (char_length(email_subject) BETWEEN 1 AND 80),
    email_body text NOT NULL CHECK (email_body <> ''),
    approved_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    matched_users integer NOT NULL DEFAULT 0 CHECK (matched_users >= 0),
    sms_reachable integer NOT NULL DEFAULT 0 CHECK (sms_reachable BETWEEN 0 AND matched_users),
    email_reachable integer NOT NULL DEFAULT 0 CHECK (email_reachable BETWEEN 0 AND matched_users)
);

CREATE TABLE campaign_recipients (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    campaign_id uuid NOT NULL REFERENCES campaigns (id),
    user_id bigint NOT NULL REFERENCES users (id),
    channel text NOT NULL CHECK (channel IN ('sms', 'email')),
    destination text NOT NULL CHECK (destination ~ '[^[:space:]]'),
    subject text,
    body text NOT NULL CHECK (body <> ''),
    UNIQUE (campaign_id, user_id, channel),
    CHECK ((channel = 'sms' AND subject IS NULL AND char_length(body) <= 160)
        OR (channel = 'email' AND subject IS NOT NULL AND char_length(subject) BETWEEN 1 AND 80))
);

-- One job per frozen payload. Workers will own the lifecycle after approval.
CREATE TABLE delivery_jobs (
    recipient_id bigint PRIMARY KEY REFERENCES campaign_recipients (id),
    status text NOT NULL DEFAULT 'pending' CHECK (status = 'pending'),
    available_at timestamptz NOT NULL DEFAULT statement_timestamp()
);
CREATE INDEX delivery_jobs_due_idx ON delivery_jobs (available_at, recipient_id);
