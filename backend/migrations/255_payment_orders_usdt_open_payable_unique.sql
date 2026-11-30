-- One open USDT payable amount per chain. Website orders and Telegram
-- invoices share it. This is the same index as sujinai-site migration
-- 261_sujin_usdt_open_payable_unique.sql. IF NOT EXISTS keeps a database
-- that already has the index unchanged.
-- Expired, cancelled, and completed rows leave the index, so a later order
-- can reuse the amount. A late transfer still matches the payable_cents
-- stored on the original order when no newer order reused it.
CREATE UNIQUE INDEX IF NOT EXISTS payment_orders_usdt_open_payable_uidx
    ON payment_orders ((provider_snapshot->>'chain'), (provider_snapshot->>'payable_cents'))
    WHERE status = 'PENDING'
      AND payment_type IN ('usdt', 'telegram_crypto')
      AND coalesce(provider_snapshot->>'payable_cents', '') <> '';
