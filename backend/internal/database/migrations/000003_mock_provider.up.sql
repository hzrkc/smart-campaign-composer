-- The provider observes HTTP traffic independently of campaign and job state.
CREATE TABLE mock_provider_keys (
    key_hash bytea PRIMARY KEY CHECK (octet_length(key_hash) = 32),
    payload_hash bytea NOT NULL CHECK (octet_length(payload_hash) = 32),
    message_id uuid UNIQUE,
    accepted_at timestamptz,
    CHECK ((message_id IS NULL) = (accepted_at IS NULL))
);

CREATE TABLE mock_provider_attempts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    key_hash bytea NOT NULL REFERENCES mock_provider_keys (key_hash),
    received_at timestamptz NOT NULL,
    channel text NOT NULL CHECK (channel IN ('sms', 'email')),
    outcome text NOT NULL CHECK (outcome IN (
        'accepted', 'disconnect', 'replay', 'conflict', 'temporary', 'permanent',
        'rate_seconds', 'rate_date'
    ))
);
CREATE INDEX mock_provider_arrivals ON mock_provider_attempts (channel, received_at);
CREATE INDEX mock_provider_by_key ON mock_provider_attempts (key_hash);
