-- Exclusive scheduling randomized per-account parameters.
--
-- Fixed parameters for every account (lock concurrency, idle release, RPM)
-- create a shared behavioural fingerprint across the pool. These columns
-- define per-group ranges; each account takes a stable deterministic value
-- inside the range (seeded by account ID), so accounts differ from each
-- other but one account never jumps between requests.
--
--   exclusive_lock_concurrency_min/max    lock-holder concurrency range
--   exclusive_idle_release_min/max_minutes lock idle-release range
--   exclusive_rpm_min/max                 per-account RPM range
--
-- Both ends 0 = not configured: fall back to the fixed values
-- (exclusive_lock_max_concurrency / exclusive_idle_release_minutes /
-- account base_rpm). Defaults seed the ranges for existing groups.
ALTER TABLE groups ADD COLUMN IF NOT EXISTS exclusive_lock_concurrency_min INT NOT NULL DEFAULT 4;
ALTER TABLE groups ADD COLUMN IF NOT EXISTS exclusive_lock_concurrency_max INT NOT NULL DEFAULT 8;
ALTER TABLE groups ADD COLUMN IF NOT EXISTS exclusive_idle_release_min_minutes INT NOT NULL DEFAULT 8;
ALTER TABLE groups ADD COLUMN IF NOT EXISTS exclusive_idle_release_max_minutes INT NOT NULL DEFAULT 16;
ALTER TABLE groups ADD COLUMN IF NOT EXISTS exclusive_rpm_min INT NOT NULL DEFAULT 10;
ALTER TABLE groups ADD COLUMN IF NOT EXISTS exclusive_rpm_max INT NOT NULL DEFAULT 20;

-- Range fields are part of the API-key auth snapshot; extend the durable
-- invalidation trigger (based on the 263 body) so out-of-band edits cannot
-- leave cached snapshots with stale ranges.
CREATE OR REPLACE FUNCTION enqueue_group_auth_cache_invalidation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    target_group_id BIGINT;
BEGIN
    target_group_id := OLD.id;
    IF TG_OP = 'UPDATE'
       AND OLD.status IS NOT DISTINCT FROM NEW.status
       AND OLD.is_exclusive IS NOT DISTINCT FROM NEW.is_exclusive
       AND OLD.allow_image_generation IS NOT DISTINCT FROM NEW.allow_image_generation
       AND OLD.platform IS NOT DISTINCT FROM NEW.platform
       AND OLD.subscription_type IS NOT DISTINCT FROM NEW.subscription_type
       AND OLD.rate_multiplier IS NOT DISTINCT FROM NEW.rate_multiplier
       AND OLD.peak_rate_enabled IS NOT DISTINCT FROM NEW.peak_rate_enabled
       AND OLD.peak_start IS NOT DISTINCT FROM NEW.peak_start
       AND OLD.peak_end IS NOT DISTINCT FROM NEW.peak_end
       AND OLD.peak_rate_multiplier IS NOT DISTINCT FROM NEW.peak_rate_multiplier
       AND OLD.profit_control_enabled IS NOT DISTINCT FROM NEW.profit_control_enabled
       AND OLD.profit_min_margin IS NOT DISTINCT FROM NEW.profit_min_margin
       AND OLD.profit_safety_buffer IS NOT DISTINCT FROM NEW.profit_safety_buffer
       AND OLD.exclusive_scheduling_enabled IS NOT DISTINCT FROM NEW.exclusive_scheduling_enabled
       AND OLD.exclusive_idle_release_minutes IS NOT DISTINCT FROM NEW.exclusive_idle_release_minutes
       AND OLD.exclusive_preempt_idle_minutes IS NOT DISTINCT FROM NEW.exclusive_preempt_idle_minutes
       AND OLD.exclusive_cooldown_min_seconds IS NOT DISTINCT FROM NEW.exclusive_cooldown_min_seconds
       AND OLD.exclusive_cooldown_max_seconds IS NOT DISTINCT FROM NEW.exclusive_cooldown_max_seconds
       AND OLD.exclusive_safety_ratio IS NOT DISTINCT FROM NEW.exclusive_safety_ratio
       AND OLD.exclusive_lock_max_concurrency IS NOT DISTINCT FROM NEW.exclusive_lock_max_concurrency
       AND OLD.exclusive_lock_concurrency_min IS NOT DISTINCT FROM NEW.exclusive_lock_concurrency_min
       AND OLD.exclusive_lock_concurrency_max IS NOT DISTINCT FROM NEW.exclusive_lock_concurrency_max
       AND OLD.exclusive_idle_release_min_minutes IS NOT DISTINCT FROM NEW.exclusive_idle_release_min_minutes
       AND OLD.exclusive_idle_release_max_minutes IS NOT DISTINCT FROM NEW.exclusive_idle_release_max_minutes
       AND OLD.exclusive_rpm_min IS NOT DISTINCT FROM NEW.exclusive_rpm_min
       AND OLD.exclusive_rpm_max IS NOT DISTINCT FROM NEW.exclusive_rpm_max
       AND OLD.deleted_at IS NOT DISTINCT FROM NEW.deleted_at THEN
        RETURN NEW;
    END IF;

    INSERT INTO auth_cache_invalidation_outbox (cache_key)
    SELECT encode(sha256(convert_to(k.key, 'UTF8')), 'hex')
    FROM api_keys AS k
    WHERE k.group_id = target_group_id
      AND k.deleted_at IS NULL
      AND k.key <> '';
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;
