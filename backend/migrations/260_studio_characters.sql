-- Creation Center character profiles, stored on the backend so they follow
-- the account across browsers and devices. Only the text profile is stored
-- (name, identity block, expressions, clothing); reference images are
-- 12-hour media links that expire and are re-linked by the user, never
-- re-signed here. The profile JSON is validated and normalized by the
-- service before it is written, so `data` is always a clean profile.
CREATE TABLE IF NOT EXISTS studio_characters (
    id TEXT NOT NULL,
    user_id BIGINT NOT NULL,
    data JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, id)
);

CREATE INDEX IF NOT EXISTS idx_studio_characters_user_updated ON studio_characters (user_id, updated_at DESC);
