//go:build embed

package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// ConfirmTelegramCryptoInvoice credits the same backend account once the transfer
// is confirmed. A repeated confirmation does not credit twice and does not create an API key.
//
// The combined image applies sujin.patch before `go build -tags embed`. That patch
// adds a metadata argument to toPaid. nil is the right value, as in #9.
// The website USDT watcher credits the happy path and does not call this method.
func (s *PaymentService) ConfirmTelegramCryptoInvoice(ctx context.Context, orderID int64, transactionRef string) error {
	if s == nil || s.entClient == nil {
		return infraerrors.ServiceUnavailable("PAYMENT_UNAVAILABLE", "payment service is unavailable")
	}
	transactionRef = strings.TrimSpace(transactionRef)
	if orderID <= 0 || transactionRef == "" || len(transactionRef) > 128 {
		return infraerrors.BadRequest("INVALID_CONFIRMATION", "order id and transaction reference are required")
	}
	order, err := s.entClient.PaymentOrder.Get(ctx, orderID)
	if err != nil {
		return infraerrors.NotFound("NOT_FOUND", "order not found")
	}
	if order.PaymentType != TelegramCryptoPaymentType || order.OrderType != payment.OrderTypeBalance {
		return infraerrors.BadRequest("INVALID_ORDER", "order is not a telegram crypto top-up")
	}
	if order.Status == OrderStatusCompleted {
		return nil
	}
	duplicate, err := s.entClient.PaymentOrder.Query().Where(
		paymentorder.PaymentTypeEQ(TelegramCryptoPaymentType),
		paymentorder.PaymentTradeNoEQ(transactionRef),
		paymentorder.IDNEQ(order.ID),
		paymentorder.StatusIn(OrderStatusPaid, OrderStatusRecharging, OrderStatusCompleted),
	).Exist(ctx)
	if err != nil {
		return fmt.Errorf("check telegram crypto transaction reference: %w", err)
	}
	if duplicate {
		return infraerrors.Conflict("DUPLICATE_TRANSACTION", "transaction reference already credited")
	}
	switch order.Status {
	case OrderStatusPending:
		if !order.ExpiresAt.IsZero() && time.Now().After(order.ExpiresAt) {
			return infraerrors.BadRequest("ORDER_EXPIRED", "top-up invoice has expired")
		}
		return s.toPaid(ctx, order, transactionRef, order.PayAmount, TelegramCryptoPaymentType, nil)
	case OrderStatusPaid, OrderStatusFailed, OrderStatusRecharging:
		return s.executeFulfillment(ctx, order.ID)
	default:
		return infraerrors.Conflict("INVALID_STATUS", "order cannot be confirmed")
	}
}
