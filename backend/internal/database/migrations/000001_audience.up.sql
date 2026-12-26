CREATE TABLE users (
    id bigint PRIMARY KEY,
    first_name text NOT NULL CHECK (btrim(first_name) <> ''),
    city text NOT NULL CHECK (btrim(city) <> ''),
    phone text,
    email text,
    sms_opt_in boolean NOT NULL DEFAULT false,
    email_opt_in boolean NOT NULL DEFAULT false
);

CREATE TABLE user_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users (id),
    event_type text NOT NULL CHECK (event_type IN ('view_product', 'add_to_cart', 'purchase')),
    occurred_at timestamptz NOT NULL
);

CREATE INDEX user_events_user_type_time_idx
    ON user_events (user_id, event_type, occurred_at);

CREATE TABLE seed_runs (
    name text PRIMARY KEY,
    seeded_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);
