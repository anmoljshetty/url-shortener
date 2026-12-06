-- Creates the urls table if it does not already exist.
-- Note: Adding UNIQUE on code tells PostgreSQL to automatically create
-- a unique B-tree index (urls_code_key), making WHERE code = $1 lookups O(log N).
CREATE TABLE IF NOT EXISTS urls (
    id           BIGSERIAL PRIMARY KEY,
    code         TEXT NOT NULL UNIQUE,
    original_url TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
