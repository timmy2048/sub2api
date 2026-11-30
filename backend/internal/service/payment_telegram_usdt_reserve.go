package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	sujinpay "github.com/timmy2048/sujinai-site/payment"
)

func telegramUSDTAmountBusy() error {
	return infraerrors.Conflict(sujinpay.USDTAmountBusyReason, "usdt_amount_busy")
}

// telegramUSDTPayableConflict reports a collision on the shared open-payable
// index. Postgres names payment_orders_usdt_open_payable_uidx and uses
// SQLSTATE 23505. The website treats that unique violation the same way.
func telegramUSDTPayableConflict(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "payment_orders_usdt_open_payable_uidx") ||
		strings.Contains(text, "23505") ||
		strings.Contains(text, "duplicate key")
}

// releaseExpiredUSDTPayableHolds frees payable slots whose deadline has passed.
// The row is cancelled, matching the website watcher: fulfillment can still
// credit a cancelled order, and the unique index no longer holds the amount.
func (s *PaymentService) releaseExpiredUSDTPayableHolds(ctx context.Context) {
	if s == nil || s.entClient == nil {
		return
	}
	orders, err := s.entClient.PaymentOrder.Query().
		Where(
			paymentorder.PaymentTypeIn(sujinpay.PaymentTypeUSDT, sujinpay.PaymentTypeTelegramCrypto),
			paymentorder.StatusEQ(OrderStatusPending),
		).
		All(ctx)
	if err != nil {
		return
	}
	now := time.Now()
	for _, order := range orders {
		if order == nil || order.ExpiresAt.IsZero() || order.ExpiresAt.After(now) {
			continue
		}
		_, _ = s.entClient.PaymentOrder.UpdateOneID(order.ID).SetStatus(OrderStatusCancelled).Save(ctx)
	}
}

func (s *PaymentService) openUSDTPayableCentsForChain(ctx context.Context, chain string) ([]int64, error) {
	if s == nil || s.entClient == nil {
		return nil, fmt.Errorf("payment service is unavailable")
	}
	orders, err := s.entClient.PaymentOrder.Query().
		Where(
			paymentorder.PaymentTypeIn(sujinpay.PaymentTypeUSDT, sujinpay.PaymentTypeTelegramCrypto),
			paymentorder.StatusEQ(OrderStatusPending),
		).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("list open usdt payable amounts: %w", err)
	}
	now := time.Now()
	taken := make([]int64, 0, len(orders))
	for _, order := range orders {
		if order == nil || !sujinpay.USDTHoldOpen(order.Status, order.ExpiresAt, now) {
			continue
		}
		got, ok := telegramUSDTOrderChain(order)
		if !ok || got != chain {
			continue
		}
		cents := sujinpay.OrderPayableCents(order.ProviderSnapshot, order.Amount)
		if cents > 0 {
			taken = append(taken, cents)
		}
	}
	return taken, nil
}

func telegramUSDTOrderChain(order *dbent.PaymentOrder) (string, bool) {
	if order == nil {
		return "", false
	}
	switch order.PaymentType {
	case sujinpay.PaymentTypeUSDT:
		chain := ""
		if order.QrCode != nil {
			chain = *order.QrCode
		}
		if _, ok := sujinpay.Chains[strings.ToLower(strings.TrimSpace(chain))]; !ok {
			return "", false
		}
		return strings.ToLower(strings.TrimSpace(chain)), true
	case sujinpay.PaymentTypeTelegramCrypto:
		return sujinpay.ChainFromInvoice(
			telegramSnapshotString(order, "chain"),
			telegramSnapshotString(order, "network"),
			telegramSnapshotString(order, "asset_id"),
			telegramSnapshotString(order, "asset_label"),
		)
	default:
		return "", false
	}
}

func telegramSnapshotString(order *dbent.PaymentOrder, key string) string {
	if order == nil || order.ProviderSnapshot == nil {
		return ""
	}
	value, _ := order.ProviderSnapshot[key].(string)
	return strings.TrimSpace(value)
}

func (s *PaymentService) insertTelegramUSDTInvoice(ctx context.Context, in TelegramCryptoInvoice, chain string, requested, payable int64) (*TelegramCryptoInvoiceResult, error) {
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
	expiresAt := now.Add(sujinpay.USDTPayWindow)
	usd := sujinpay.CentsToUSD(payable)
	cryptoAmount := sujinpay.FormatUSDCents(payable)
	order, err := tx.PaymentOrder.Create().
		SetUserID(in.UserID).
		SetUserEmail(strings.TrimSpace(in.UserEmail)).
		SetUserName(strings.TrimSpace(in.UserName)).
		SetAmount(usd).
		SetPayAmount(usd).
		SetFeeRate(0).
		SetBonusAmount(0).
		SetRechargeCode("").
		SetOutTradeNo(outTradeNo).
		SetPaymentType(TelegramCryptoPaymentType).
		SetPaymentTradeNo("").
		SetProviderKey(TelegramCryptoPaymentType).
		SetOrderType(payment.OrderTypeBalance).
		SetStatus(OrderStatusPending).
		SetExpiresAt(expiresAt).
		SetClientIP("").
		SetSrcHost("telegram").
		SetProviderSnapshot(map[string]any{
			"channel":         "telegram",
			"asset_id":        strings.TrimSpace(in.AssetID),
			"asset_label":     strings.TrimSpace(in.AssetLabel),
			"network":         strings.TrimSpace(in.Network),
			"chain":           chain,
			"address":         strings.TrimSpace(in.Address),
			"requested_cents": strconv.FormatInt(requested, 10),
			"payable_cents":   strconv.FormatInt(payable, 10),
			"crypto_amount":   cryptoAmount,
		}).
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
		BalanceCredit: usd,
		CryptoAmount:  cryptoAmount,
		AssetLabel:    strings.TrimSpace(in.AssetLabel),
		Network:       strings.TrimSpace(in.Network),
		Address:       strings.TrimSpace(in.Address),
		ExpiresAt:     expiresAt,
	}, nil
}
