package telegram

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestQuoteCryptoUsesBalancePerUnit(t *testing.T) {
	amount, err := QuoteCrypto(decimal.RequireFromString("10"), decimal.RequireFromString("2"), 0)
	require.NoError(t, err)
	require.Equal(t, "5", amount)
}

func TestParseBalanceCreditRejectsExtraPrecision(t *testing.T) {
	_, err := ParseBalanceCredit("10.125")
	require.Error(t, err)
	parsed, err := ParseBalanceCredit("10.50")
	require.NoError(t, err)
	require.True(t, parsed.Equal(decimal.RequireFromString("10.5")))
}
