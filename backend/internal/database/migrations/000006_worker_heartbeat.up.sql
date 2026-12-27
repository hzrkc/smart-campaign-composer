-- Last poll by any worker. The database clock is shared by API and workers.
CREATE TABLE worker_heartbeat (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    last_seen timestamptz NOT NULL
);
