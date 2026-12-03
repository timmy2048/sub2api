-- Studio (Creation Center) generations are billed from the user's wallet
-- balance via their signed-in session, not via an API key, so their
-- usage_logs rows have no api_key_id. Allow NULL so studio generations can
-- be recorded in the main usage pipeline (admin usage records and the user's
-- own usage history) instead of only in studio_creations.
ALTER TABLE usage_logs ALTER COLUMN api_key_id DROP NOT NULL;
