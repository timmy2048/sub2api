-- Exclusive scheduling （专属方案） group parameters.
--
-- exclusive_scheduling_enabled is intentionally decoupled from is_exclusive
-- (which only controls group visibility / binding access, and defaults to
-- true for subscription groups). Only groups with the scheduling switch on
-- run the locked (one customer per account) scheduler; every other group
-- keeps the existing shared scheduling behaviour unchanged.
--
-- The remaining columns tune the lock lifecycle and are only consulted when
-- the switch is on:
--   exclusive_idle_release_minutes    lock auto-release after this idle gap
--   exclusive_preempt_idle_minutes    under contention, locks idle at least
--                                     this long may be preempted
--   exclusive_cooldown_min_seconds    funnel cooldown lower bound
--   exclusive_cooldown_max_seconds    funnel cooldown upper bound
--   exclusive_safety_ratio            funnel safety line = platform stop
--                                     threshold * ratio (0.85 default)
--   exclusive_lock_max_concurrency    max concurrent in-flight requests for
--                                     the lock holder on one account
--                                     (0 = account concurrency slot limit)
ALTER TABLE groups ADD COLUMN IF NOT EXISTS exclusive_scheduling_enabled BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE groups ADD COLUMN IF NOT EXISTS exclusive_idle_release_minutes INT NOT NULL DEFAULT 12;
ALTER TABLE groups ADD COLUMN IF NOT EXISTS exclusive_preempt_idle_minutes INT NOT NULL DEFAULT 3;
ALTER TABLE groups ADD COLUMN IF NOT EXISTS exclusive_cooldown_min_seconds INT NOT NULL DEFAULT 60;
ALTER TABLE groups ADD COLUMN IF NOT EXISTS exclusive_cooldown_max_seconds INT NOT NULL DEFAULT 3600;
ALTER TABLE groups ADD COLUMN IF NOT EXISTS exclusive_safety_ratio DECIMAL(10,4) NOT NULL DEFAULT 0.85;
ALTER TABLE groups ADD COLUMN IF NOT EXISTS exclusive_lock_max_concurrency INT NOT NULL DEFAULT 5;

-- Concurrency peak rollup for the exclusive usage dashboard. The sampler
-- periodically records the current per-account concurrency; the dashboard
-- reads MAX(peak_concurrency) per bucket. Rows are hourly buckets in UTC.
CREATE TABLE IF NOT EXISTS account_concurrency_rollup (
    account_id BIGINT NOT NULL,
    bucket_start TIMESTAMPTZ NOT NULL,
    peak_concurrency INT NOT NULL DEFAULT 0,
    sample_count INT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (account_id, bucket_start)
);
CREATE INDEX IF NOT EXISTS idx_account_concurrency_rollup_bucket
    ON account_concurrency_rollup (bucket_start);

-- Exclusive-scheduling fields are part of the API-key auth snapshot and gate
-- the locked scheduler; extend the durable invalidation trigger (based on
-- the latest function body from 193) so out-of-band group edits cannot leave
-- cached snapshots using stale exclusive-scheduling inputs.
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
