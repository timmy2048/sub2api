-- One-time codes that attach a Telegram user to an existing website user.
-- Only the SHA-256 hash is stored. The code itself is shown once to the signed-in user.

CREATE TABLE IF NOT EXISTS telegram_bind_codes (
    code_hash   TEXT PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at  TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS telegram_bind_codes_user_id_idx
    ON telegram_bind_codes (user_id);

COMMENT ON TABLE telegram_bind_codes IS
    'One-time codes that link a Telegram user to a website user. The plaintext code is not stored.';
