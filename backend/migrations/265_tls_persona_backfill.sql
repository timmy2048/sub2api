-- TLS persona backfill (persona set-wise differentiation).
--
-- Every Anthropic OAuth/SetupToken account gets a stable persona assignment
-- in extra.tls_persona: a captured TLS ClientHello template paired with the
-- matching X-Stainless OS/Arch/Runtime headers (see
-- backend/internal/service/tls_persona.go). Without this, the whole pool
-- shares one Node.js handshake + one default header set and can be clustered
-- by fingerprint.
--
-- Assignment is deterministic from the account ID seed, identical to
-- service.TLSPersonaForAccountID:
--   idx = ((id * 2654435761) mod 2^32) / 2^29   (top 3 bits, 8 personas)
-- The persona list order below must stay in sync with tlsPersonas in
-- tls_persona.go (append-only).
--
-- Idempotent: accounts that already carry a valid persona are untouched, so
-- re-running (or a later manual reassignment in the edit UI) is preserved.
-- This covers existing pool accounts (e.g. the first exclusive-group
-- account) on the next deploy; identity headers are aligned to the persona
-- at read time, so no Redis fingerprint cache clear is required.
UPDATE accounts
SET extra = jsonb_set(
        COALESCE(extra, '{}'::jsonb),
        '{tls_persona}',
        to_jsonb(CASE (((id * 2654435761) % 4294967296) / 536870912)::int
            WHEN 0 THEN 'macos-arm64-node24.3'
            WHEN 1 THEN 'linux-x64-node22.19'
            WHEN 2 THEN 'windows-x64-node20.19'
            WHEN 3 THEN 'linux-arm64-node24.3'
            WHEN 4 THEN 'macos-x64-node20.19'
            WHEN 5 THEN 'linux-x64-node24.22'
            WHEN 6 THEN 'windows-x64-node22.19'
            ELSE 'linux-arm64-node20.19'
        END),
        true
    ),
    updated_at = NOW()
WHERE platform = 'anthropic'
  AND type IN ('oauth', 'setup-token')
  AND deleted_at IS NULL
  AND COALESCE(extra ->> 'tls_persona', '') NOT IN (
        'macos-arm64-node24.3',
        'linux-x64-node22.19',
        'windows-x64-node20.19',
        'linux-arm64-node24.3',
        'macos-x64-node20.19',
        'linux-x64-node24.22',
        'windows-x64-node22.19',
        'linux-arm64-node20.19'
  );
