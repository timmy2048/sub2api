package service

import (
	"testing"
	"time"
)

func TestValidateTelegramCryptoInvoiceAcceptsTwoDecimalCredit(t *testing.T) {
	err := validateTelegramCryptoInvoice(TelegramCryptoInvoice{
		UserID:        4,
		UserEmail:     "tg-4" + TelegramSyntheticEmailDomain,
		BalanceCredit: 10.5,
		CryptoAmount:  "5",
		AssetID:       "asset-a",
		AssetLabel:    "label-a",
		Network:       "net-a",
		Address:       "addr-a",
		ExpiresAt:     time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestValidateTelegramCryptoInvoiceRejectsExtraPrecision(t *testing.T) {
	err := validateTelegramCryptoInvoice(TelegramCryptoInvoice{
		UserID:        4,
		UserEmail:     "tg-4" + TelegramSyntheticEmailDomain,
		BalanceCredit: 10.555,
		CryptoAmount:  "5",
		AssetID:       "asset-a",
		AssetLabel:    "label-a",
		Network:       "net-a",
		Address:       "addr-a",
		ExpiresAt:     time.Now().Add(time.Hour),
	})
	if err == nil {
		t.Fatal("expected extra precision to be rejected")
	}
}
