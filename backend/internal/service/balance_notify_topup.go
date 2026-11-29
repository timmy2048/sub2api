package service

import (
	"context"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/payment"
)

// creditedBalanceTopUpStatuses are balance orders whose payment was credited.
// Refund statuses are included because a refund can start only after fulfillment
// marks the order completed. Paid, recharging, pending, failed, and cancelled
// orders are not credited yet.
var creditedBalanceTopUpStatuses = []string{
	OrderStatusCompleted,
	OrderStatusRefundRequested,
	OrderStatusRefunding,
	OrderStatusRefundPending,
	OrderStatusPartiallyRefunded,
	OrderStatusRefunded,
	OrderStatusRefundFailed,
}

func balanceTopUpStatusCountsAsCredited(status string) bool {
	for _, candidate := range creditedBalanceTopUpStatuses {
		if status == candidate {
			return true
		}
	}
	return false
}

type paymentOrderTopUpReader struct {
	client *dbent.Client
}

func newPaymentOrderTopUpReader(client *dbent.Client) CreditedBalanceTopUpReader {
	return &paymentOrderTopUpReader{client: client}
}

// HasCreditedBalanceTopUp is true when the user has a balance order that was
// paid (pay amount above zero) and then credited. Admin balance gifts, redeem
// codes, and affiliate transfers do not create these orders.
func (r *paymentOrderTopUpReader) HasCreditedBalanceTopUp(ctx context.Context, userID int64) (bool, error) {
	if r == nil || r.client == nil || userID <= 0 {
		return false, nil
	}
	return r.client.PaymentOrder.Query().Where(
		paymentorder.UserIDEQ(userID),
		paymentorder.OrderTypeEQ(payment.OrderTypeBalance),
		paymentorder.PayAmountGT(0),
		paymentorder.StatusIn(creditedBalanceTopUpStatuses...),
	).Exist(ctx)
}
