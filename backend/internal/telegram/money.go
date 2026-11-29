package telegram

import (
	"errors"
	"strings"

	"github.com/shopspring/decimal"
)

var errAmountInvalid = errors.New("invalid amount")

// ParseBalanceCredit reads the account balance the user wants to add.
// At most two decimal places are accepted.
func ParseBalanceCredit(raw string) (decimal.Decimal, error) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, ",", "."))
	if raw == "" {
		return decimal.Decimal{}, errAmountInvalid
	}
	amount, err := decimal.NewFromString(raw)
	if err != nil || !amount.IsPositive() || amount.Exponent() < -2 {
		return decimal.Decimal{}, errAmountInvalid
	}
	if amount.GreaterThan(decimal.NewFromInt(1_000_000)) {
		return decimal.Decimal{}, errAmountInvalid
	}
	return amount, nil
}

// QuoteCrypto converts an account-balance credit into the asset amount the user sends.
// balancePerUnit is the account balance credited for one unit of the asset.
func QuoteCrypto(credit, balancePerUnit decimal.Decimal, decimals int32) (string, error) {
	if !credit.IsPositive() || !balancePerUnit.IsPositive() || decimals < 0 || decimals > 18 {
		return "", errAmountInvalid
	}
	units := credit.Div(balancePerUnit).Round(decimals)
	if !units.IsPositive() {
		return "", errAmountInvalid
	}
	return units.String(), nil
}
