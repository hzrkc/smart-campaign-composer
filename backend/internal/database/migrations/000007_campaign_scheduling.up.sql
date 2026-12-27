ALTER TABLE campaigns ADD COLUMN scheduled_at timestamptz
    CHECK (scheduled_at IS NULL OR (isfinite(scheduled_at) AND scheduled_at > approved_at));
