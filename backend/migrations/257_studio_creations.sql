-- Creation Center history for signed-in image and video generations.
-- Media bytes stay in object storage; this table only stores the user-owned record.
CREATE TABLE IF NOT EXISTS studio_creations (
    id TEXT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    kind TEXT NOT NULL,
    mode TEXT NOT NULL,
    prompt TEXT NOT NULL DEFAULT '',
    model TEXT NOT NULL,
    aspect_ratio TEXT,
    duration INT,
    status TEXT NOT NULL,
    media_url TEXT,
    r2_key TEXT,
    cost NUMERIC(12, 6) NOT NULL DEFAULT 0,
    error_message TEXT,
    muse_task_id TEXT,
    request_id TEXT,
    charged BOOLEAN NOT NULL DEFAULT FALSE,
    refunded BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_studio_creations_user_created ON studio_creations (user_id, created_at DESC);
