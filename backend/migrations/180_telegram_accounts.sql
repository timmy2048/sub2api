-- 素槿 (SuJin AI) Telegram accounts share the users table.
-- Website registration is unchanged. Bot accounts cannot sign in with a password.

ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_signup_source_check;

ALTER TABLE users
    ADD CONSTRAINT users_signup_source_check
    CHECK (signup_source IN ('email', 'linuxdo', 'wechat', 'oidc', 'github', 'google', 'dingtalk', 'telegram'));

CREATE TABLE IF NOT EXISTS telegram_accounts (
    id                BIGSERIAL PRIMARY KEY,
    user_id           BIGINT NOT NULL REFERENCES users (id),
    telegram_user_id  BIGINT NOT NULL,
    telegram_username TEXT NOT NULL DEFAULT '',
    display_name      TEXT NOT NULL DEFAULT '',
    ui_language       VARCHAR(16) NOT NULL DEFAULT 'ru',
    pending_action    VARCHAR(32) NOT NULL DEFAULT '',
    pending_payload   JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT telegram_accounts_ui_language_check
        CHECK (ui_language IN ('ru', 'en', 'zh-Hant'))
);

CREATE UNIQUE INDEX IF NOT EXISTS telegram_accounts_telegram_user_id_uidx
    ON telegram_accounts (telegram_user_id);

CREATE UNIQUE INDEX IF NOT EXISTS telegram_accounts_user_id_uidx
    ON telegram_accounts (user_id);

COMMENT ON TABLE telegram_accounts IS
    'Links a Telegram user to a 素槿 (SuJin AI) backend user. One Telegram user is one backend account.';
