package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTLSPersonaBackfillMigration(t *testing.T) {
	content, err := FS.ReadFile("265_tls_persona_backfill.sql")
	require.NoError(t, err)

	sql := strings.Join(strings.Fields(string(content)), " ")
	// Only Anthropic OAuth/SetupToken pool accounts, never deleted rows.
	require.Contains(t, sql, "platform = 'anthropic'")
	require.Contains(t, sql, "type IN ('oauth', 'setup-token')")
	require.Contains(t, sql, "deleted_at IS NULL")
	// Deterministic account-ID seed, identical to
	// service.TLSPersonaForAccountID.
	require.Contains(t, sql, "((id * 2654435761) % 4294967296) / 536870912")
	// All 8 personas, in tls_persona.go order, and idempotent guard so a
	// valid existing/manual assignment is preserved.
	for _, name := range []string{
		"macos-arm64-node24.3",
		"linux-x64-node22.19",
		"windows-x64-node20.19",
		"linux-arm64-node24.3",
		"macos-x64-node20.19",
		"linux-x64-node24.22",
		"windows-x64-node22.19",
		"linux-arm64-node20.19",
	} {
		require.Contains(t, sql, "'"+name+"'")
	}
	require.Contains(t, sql, "COALESCE(extra ->> 'tls_persona', '') NOT IN")
}
