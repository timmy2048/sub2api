package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// TelegramCryptoPaymentType marks a balance top-up created by the 素槿 (SuJin AI) bot.
// It is not a card or Stripe checkout.
const TelegramCryptoPaymentType = "telegram_crypto"

const telegramCryptoMaxPending = 3

// TelegramCryptoInvoice is a pending crypto top-up for one backend account.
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

// CreateTelegramCryptoInvoice records a pending top-up. It does not credit balance
// and it does not create an API key.
func (s *PaymentService) CreateTelegramCryptoInvoice(ctx context.Context, in TelegramCryptoInvoice) (*TelegramCryptoInvoiceResult, error) {
	if s == nil || s.entClient == nil {
		return nil, infraerrors.ServiceUnavailable("PAYMENT_UNAVAILABLE", "payment service is unavailable")
	}
	if err := validateTelegramCryptoInvoice(in); err != nil {
		return nil, err
	}
	credit := roundBalanceCredit(in.BalanceCredit)
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin telegram crypto invoice: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	pending, err := tx.PaymentOrder.Query().Where(
		paymentorder.UserIDEQ(in.UserID),
		paymentorder.PaymentTypeEQ(TelegramCryptoPaymentType),
		paymentorder.StatusEQ(OrderStatusPending),
	).Count(ctx)
	if err != nil {
		return nil, fmt.Errorf("count pending telegram invoices: %w", err)
	}
	if pending >= telegramCryptoMaxPending {
		return nil, infraerrors.TooManyRequests("TOO_MANY_PENDING", "too many pending top-ups")
	}

	outTradeNo, err := s.allocateOutTradeNo(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	snapshot := map[string]any{
		"channel":       "telegram",
		"asset_id":      strings.TrimSpace(in.AssetID),
		"asset_label":   strings.TrimSpace(in.AssetLabel),
		"network":       strings.TrimSpace(in.Network),
		"crypto_amount": strings.TrimSpace(in.CryptoAmount),
		"address":       strings.TrimSpace(in.Address),
	}
	if chain := strings.TrimSpace(in.Chain); chain != "" {
		snapshot["chain"] = chain
	}
	order, err := tx.PaymentOrder.Create().
		SetUserID(in.UserID).
		SetUserEmail(strings.TrimSpace(in.UserEmail)).
		SetUserName(strings.TrimSpace(in.UserName)).
		SetAmount(credit).
		SetPayAmount(credit).
		SetFeeRate(0).
		SetBonusAmount(0).
		SetRechargeCode("").
		SetOutTradeNo(outTradeNo).
		SetPaymentType(TelegramCryptoPaymentType).
		SetPaymentTradeNo("").
		SetProviderKey(TelegramCryptoPaymentType).
		SetOrderType(payment.OrderTypeBalance).
		SetStatus(OrderStatusPending).
		SetExpiresAt(in.ExpiresAt).
		SetClientIP("").
		SetSrcHost("telegram").
		SetProviderSnapshot(snapshot).
		SetCreatedAt(now).
		SetUpdatedAt(now).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create telegram crypto invoice: %w", err)
	}
	code := fmt.Sprintf("PAY-%d-%d", order.ID, now.UnixNano()%100000)
	if _, err := tx.PaymentOrder.UpdateOneID(order.ID).SetRechargeCode(code).Save(ctx); err != nil {
		return nil, fmt.Errorf("set telegram crypto recharge code: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit telegram crypto invoice: %w", err)
	}
	return &TelegramCryptoInvoiceResult{
		OrderID:       order.ID,
		OutTradeNo:    outTradeNo,
		BalanceCredit: credit,
		CryptoAmount:  strings.TrimSpace(in.CryptoAmount),
		AssetLabel:    strings.TrimSpace(in.AssetLabel),
		Network:       strings.TrimSpace(in.Network),
		Address:       strings.TrimSpace(in.Address),
		ExpiresAt:     in.ExpiresAt,
	}, nil
}
