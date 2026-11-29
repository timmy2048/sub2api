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

func TestLoadFromEnvRejectsInvalidAssetsWithoutEchoingValues(t *testing.T) {
	t.Setenv(envBotToken, "test-token")
	marker := "addr-do-not-leak"
	t.Setenv(envCryptoAssets, "not-json "+marker)
	_, err := LoadFromEnv()
	require.Error(t, err)
	require.NotContains(t, err.Error(), marker)
	require.NotContains(t, err.Error(), "test-token")
}

func TestLoadFromEnvRequiresConfirmSecretWhenAssetsExist(t *testing.T) {
	t.Setenv(envBotToken, "test-token")
	t.Setenv(envCryptoAssets, `[{"id":"asset-a","label":"label-a","network":"net-a","address":"addr-a","balance_per_unit":"2","decimals":0}]`)
	t.Setenv(envConfirmSecret, "")
	_, err := LoadFromEnv()
	require.Error(t, err)
	require.NotContains(t, err.Error(), "addr-a")
}

func TestLoadFromEnvGroupDefaults(t *testing.T) {
	t.Setenv(envBotToken, "test-token")
	t.Setenv(envGroupID, "")
	t.Setenv(envGroupName, "")
	t.Setenv(envCryptoAssets, "")
	t.Setenv(envConfirmSecret, "")
	t.Setenv(envWebhookURL, "")
	cfg, err := LoadFromEnv()
	require.NoError(t, err)
	require.Equal(t, DefaultGroupName, cfg.Group.Name)
	require.False(t, cfg.Group.IDSet)
	require.False(t, cfg.Group.NameSet)
}
