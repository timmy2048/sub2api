-- SuJin AI owned media jobs for Meta Muse image and video delivery.
CREATE TABLE IF NOT EXISTS muse_media_tasks (
    id TEXT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    api_key_id BIGINT NOT NULL,
    account_id BIGINT,
    group_id BIGINT,
    kind TEXT NOT NULL,
    model TEXT NOT NULL,
    prompt TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    progress INT NOT NULL DEFAULT 0,
    upstream_task_id TEXT,
    r2_key TEXT,
    public_url TEXT,
    bytes BIGINT NOT NULL DEFAULT 0,
    error TEXT,
    price_usd NUMERIC(12, 6) NOT NULL DEFAULT 0,
    charged BOOLEAN NOT NULL DEFAULT FALSE,
    refunded BOOLEAN NOT NULL DEFAULT FALSE,
    request_id TEXT,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_muse_media_tasks_owner ON muse_media_tasks (user_id, api_key_id);
CREATE INDEX IF NOT EXISTS idx_muse_media_tasks_status ON muse_media_tasks (status);
CREATE INDEX IF NOT EXISTS idx_muse_media_tasks_expires ON muse_media_tasks (expires_at);
