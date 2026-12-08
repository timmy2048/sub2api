-- User acquisition source attribution (Option A).
--
-- users.source records where a newly registered user came from, captured
-- once at registration (utm_source / Referer domain / invite / telegram)
-- and never changed afterwards. Stored as a plain string key so new
-- sources can be introduced without a code change; the frontend maps
-- known keys to display labels and shows unknown keys as-is.
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'direct';

-- Existing users predate attribution; backfill them as direct visits
-- (user decision 2026-12-08, never leave blank / "unknown").
UPDATE users SET source = 'direct' WHERE source IS NULL OR source = '';

CREATE INDEX IF NOT EXISTS idx_users_source ON users (source);
