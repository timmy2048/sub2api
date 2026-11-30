package telegram

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadFromEnvDisabledWithoutToken(t *testing.T) {
	t.Setenv(envBotToken, "")
	cfg, err := LoadFromEnv()
	require.NoError(t, err)
	require.False(t, cfg.Enabled)
}

func TestLoadFromEnvIgnoresCryptoAssetJSON(t *testing.T) {
	t.Setenv(envBotToken, "test-token")
	marker := "addr-do-not-leak"
	t.Setenv("TELEGRAM_CRYPTO_ASSETS", "not-json "+marker)
	t.Setenv(envConfirmSecret, "")
	cfg, err := LoadFromEnv()
	require.NoError(t, err)
	require.True(t, cfg.Enabled)
	require.Empty(t, cfg.ConfirmSecret)
	require.NotContains(t, marker, cfg.Token)
}

func TestLoadFromEnvDoesNotRequireConfirmSecret(t *testing.T) {
	t.Setenv(envBotToken, "test-token")
	t.Setenv("TELEGRAM_CRYPTO_ASSETS", `[{"id":"asset-a","label":"label-a","network":"net-a","address":"addr-a","balance_per_unit":"2","decimals":0}]`)
	t.Setenv(envConfirmSecret, "")
	cfg, err := LoadFromEnv()
	require.NoError(t, err)
	require.True(t, cfg.Enabled)
	require.Empty(t, cfg.ConfirmSecret)
}

func TestLoadFromEnvGroupDefaults(t *testing.T) {
	t.Setenv(envBotToken, "test-token")
	t.Setenv(envGroupID, "")
	t.Setenv(envGroupName, "")
	t.Setenv("TELEGRAM_CRYPTO_ASSETS", "")
	t.Setenv(envConfirmSecret, "")
	t.Setenv(envWebhookURL, "")
	cfg, err := LoadFromEnv()
	require.NoError(t, err)
	require.Equal(t, DefaultGroupName, cfg.Group.Name)
	require.False(t, cfg.Group.IDSet)
	require.False(t, cfg.Group.NameSet)
}
