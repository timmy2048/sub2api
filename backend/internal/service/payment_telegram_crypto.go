package service

import (
	"context"
	"math"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	sujinpay "github.com/timmy2048/sujinai-site/payment"
)

// TelegramCryptoPaymentType marks a balance top-up created by the 素槿 (SuJin AI) bot.
// It is not a card or Stripe checkout.
const TelegramCryptoPaymentType = "telegram_crypto"

const telegramCryptoMaxPending = 3

// TelegramCryptoInvoice is a pending crypto top-up for one backend account.
// BalanceCredit is the USD amount the user asked for. The stored credit is the
// reserved payable amount, which may be up to five cents lower.
type TelegramCryptoInvoice struct {
	UserID        int64
	UserEmail     string
	UserName      string
	BalanceCredit float64
	CryptoAmount  string
	AssetID       string
	AssetLabel    string
	Network       string
	// Chain is the optional canonical id ethereum, bsc, or polygon.
	Chain     string
	Address   string
	ExpiresAt time.Time
}

// TelegramCryptoInvoiceResult is what the bot shows to the user and what admin stores.
// BalanceCredit and CryptoAmount are the reserved payable amount, credited 1:1.
type TelegramCryptoInvoiceResult struct {
	OrderID       int64
	OutTradeNo    string
	BalanceCredit float64
	CryptoAmount  string
	AssetLabel    string
	Network       string
	Address       string
	ExpiresAt     time.Time
}

func validateTelegramCryptoInvoice(in TelegramCryptoInvoice) error {
	if in.UserID <= 0 {
		return infraerrors.BadRequest("INVALID_USER", "user is required")
	}
	if strings.TrimSpace(in.UserEmail) == "" {
		return infraerrors.BadRequest("INVALID_USER", "user email is required")
	}
	if !isValidProviderAmount(in.BalanceCredit) {
		return infraerrors.BadRequest("INVALID_AMOUNT", "balance credit must be positive")
	}
	if math.Abs(in.BalanceCredit-roundBalanceCredit(in.BalanceCredit)) > 0.0000001 {
		return infraerrors.BadRequest("INVALID_AMOUNT", "balance credit supports two decimal places")
	}
	if strings.TrimSpace(in.CryptoAmount) == "" || strings.TrimSpace(in.AssetID) == "" ||
		strings.TrimSpace(in.AssetLabel) == "" || strings.TrimSpace(in.Network) == "" ||
		strings.TrimSpace(in.Address) == "" {
		return infraerrors.BadRequest("INVALID_ASSET", "crypto asset details are required")
	}
	if in.ExpiresAt.IsZero() || !in.ExpiresAt.After(time.Now()) {
		return infraerrors.BadRequest("INVALID_EXPIRY", "invoice expiry must be in the future")
	}
	return nil
}

func roundBalanceCredit(amount float64) float64 {
	return math.Round(amount*100) / 100
}

// CreateTelegramCryptoInvoice reserves a unique USDT payable amount and records
// a pending top-up. It does not credit balance and it does not create an API key.
// The reserved amount is what the user must send and what is credited 1:1.
// The payable slot stays open for the website USDT window.
func (s *PaymentService) CreateTelegramCryptoInvoice(ctx context.Context, in TelegramCryptoInvoice) (*TelegramCryptoInvoiceResult, error) {
	if s == nil || s.entClient == nil {
		return nil, infraerrors.ServiceUnavailable("PAYMENT_UNAVAILABLE", "payment service is unavailable")
	}
	in.ExpiresAt = time.Now().Add(sujinpay.USDTPayWindow)
	if err := validateTelegramCryptoInvoice(in); err != nil {
		return nil, err
	}
	requested := sujinpay.USDToCents(in.BalanceCredit)
	if requested < sujinpay.USDTMinPayableCents {
		return nil, infraerrors.BadRequest("AMOUNT_TOO_SMALL", "amount is below the 1.00 USD minimum")
	}
	chain, ok := sujinpay.ChainFromInvoice(in.Chain, in.Network, in.AssetID, in.AssetLabel)
	if !ok {
		return nil, infraerrors.BadRequest("UNSUPPORTED_NETWORK", "choose Ethereum, BNB Chain, or Polygon")
	}
	s.releaseExpiredUSDTPayableHolds(ctx)

	blocked := make([]int64, 0, int(sujinpay.USDTSlotSpanCents)+1)
	var lastErr error
	for attempt := 0; attempt <= int(sujinpay.USDTSlotSpanCents); attempt++ {
		taken, err := s.openUSDTPayableCentsForChain(ctx, chain)
		if err != nil {
			return nil, err
		}
		taken = append(taken, blocked...)
		payable, reserved := sujinpay.ReserveUSDTAmount(requested, taken)
		if !reserved {
			return nil, telegramUSDTAmountBusy()
		}
		result, err := s.insertTelegramUSDTInvoice(ctx, in, chain, requested, payable)
		if err == nil {
			return result, nil
		}
		lastErr = err
		if !telegramUSDTPayableConflict(err) {
			return nil, err
		}
		blocked = append(blocked, payable)
	}
	if lastErr != nil && !telegramUSDTPayableConflict(lastErr) {
		return nil, lastErr
	}
	return nil, telegramUSDTAmountBusy()
}
