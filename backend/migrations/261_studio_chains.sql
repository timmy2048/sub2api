-- Layer 3 long-form video chaining (step-by-step confirmation mode).
--
-- muse_media_tasks gains the Muse "triple" (conversation / turn / output)
-- that the engine records on each completed video, plus the wall-clock
-- duration of the delivered clip and the extend-attribution verdict the
-- engine returns for chained segments. The triple is what makes a video
-- extendable: without it the engine 409s every extend call.
ALTER TABLE muse_media_tasks
    ADD COLUMN IF NOT EXISTS muse_conversation TEXT,
    ADD COLUMN IF NOT EXISTS muse_turn TEXT,
    ADD COLUMN IF NOT EXISTS muse_output TEXT,
    ADD COLUMN IF NOT EXISTS duration_ms BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS attribution_verdict TEXT;

-- One row per long-form chain. segments is the ordered per-segment state
-- ({index, text, status, video_id, error, verdict, cost, charged,
-- refunded, request_id}); the chain status is the user-facing state
-- (active / awaiting_confirmation / completed / failed / stopped).
CREATE TABLE IF NOT EXISTS studio_chains (
    id TEXT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    character_id TEXT,
    segments JSONB NOT NULL DEFAULT '[]'::jsonb,
    current_index INT NOT NULL DEFAULT 0,
    target_steps INT NOT NULL,
    status TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_studio_chains_user_created ON studio_chains (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_studio_chains_active ON studio_chains (status, created_at ASC);
