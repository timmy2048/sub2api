package sujinpay

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	// USDTAmountBusyReason is the API reason when every payable slot for the
	// requested amount is already reserved on that chain.
	USDTAmountBusyReason = "USDT_AMOUNT_BUSY"

	// USDTMinPayableCents is the shop minimum. A slot never drops below it.
	USDTMinPayableCents int64 = 100

	// USDTSlotSpanCents is the lowest offset under the requested amount.
	// Slots are the request, then one cent less, down to this many cents.
	// A 10.00 request uses 10.00 through 9.95: six slots.
	USDTSlotSpanCents int64 = 5

	// USDTPayWindow is how long a USDT top-up keeps its payable slot.
	USDTPayWindow = 30 * time.Minute

	// PaymentTypeUSDT is a website balance order paid in USDT.
	PaymentTypeUSDT = "usdt"
	// PaymentTypeTelegramCrypto is a Telegram invoice. USDT invoices on
	// Ethereum, BNB Chain, and Polygon share payable slots with website orders.
	PaymentTypeTelegramCrypto = "telegram_crypto"
)

// USDToCents rounds a USD or USDT amount to cents.
// Non-finite values are 0.
func USDToCents(amount float64) int64 {
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return 0
	}
	return int64(math.Round(amount * 100))
}

// CentsToUSD converts an integer cent amount to a dollar float.
func CentsToUSD(cents int64) float64 {
	if cents < 0 {
		return -CentsToUSD(-cents)
	}
	return float64(cents) / 100
}

// FormatUSDCents renders cents as a 2-decimal USD string.
func FormatUSDCents(cents int64) string {
	return formatMinor(cents, 2)
}

// ReserveUSDTAmount picks the highest free payable slot at or below
// requestedCents. Slots step down by one cent. The floor is requestedCents
// minus USDTSlotSpanCents, and never below USDTMinPayableCents. A request
// under the minimum has no slot. taken holds payable cents already reserved
// on this chain by any open website or Telegram order. A taken candidate is
// skipped. The bool is false when every slot is taken.
func ReserveUSDTAmount(requestedCents int64, taken []int64) (int64, bool) {
	if requestedCents < USDTMinPayableCents {
		return 0, false
	}
	floor := requestedCents - USDTSlotSpanCents
	if floor < USDTMinPayableCents {
		floor = USDTMinPayableCents
	}
	used := make(map[int64]struct{}, len(taken))
	for _, cents := range taken {
		if cents > 0 {
			used[cents] = struct{}{}
		}
	}
	for cents := requestedCents; cents >= floor; cents-- {
		if _, held := used[cents]; held {
			continue
		}
		return cents, true
	}
	return 0, false
}

// USDTHoldOpen reports whether an order still reserves its payable amount.
// Pending orders with no deadline, or a deadline still in the future, hold
// the slot. Expired, cancelled, and completed orders do not.
func USDTHoldOpen(status string, expiresAt, now time.Time) bool {
	if !strings.EqualFold(strings.TrimSpace(status), "pending") {
		return false
	}
	if expiresAt.IsZero() {
		return true
	}
	return expiresAt.After(now)
}

// OrderPayableCents is the unique amount the payer must send and the amount
// credited 1:1. payable_cents wins. crypto_amount is what a Telegram invoice
// shows. Amount is the fallback for orders stored before unique slots.
func OrderPayableCents(snapshot map[string]any, amount float64) int64 {
	if cents, ok := snapshotWholeCents(snapshot, "payable_cents"); ok {
		return cents
	}
	if cents, ok := snapshotDecimalCents(snapshot, "crypto_amount"); ok {
		return cents
	}
	cents := USDToCents(amount)
	if cents <= 0 {
		return 0
	}
	return cents
}

// OrderRequestedCents is the amount the user asked for, before the unique
// slot stepped down. Orders without requested_cents used Amount for both.
func OrderRequestedCents(snapshot map[string]any, amount float64) int64 {
	if cents, ok := snapshotWholeCents(snapshot, "requested_cents"); ok {
		return cents
	}
	cents := USDToCents(amount)
	if cents <= 0 {
		return 0
	}
	return cents
}

func snapshotWholeCents(snapshot map[string]any, key string) (int64, bool) {
	if snapshot == nil {
		return 0, false
	}
	value, ok := snapshot[key]
	if !ok || value == nil {
		return 0, false
	}
	switch v := value.(type) {
	case string:
		v = strings.TrimSpace(v)
		if v == "" || strings.Contains(v, ".") {
			return 0, false
		}
		cents, err := strconv.ParseInt(v, 10, 64)
		if err != nil || cents <= 0 {
			return 0, false
		}
		return cents, true
	case int:
		if v <= 0 {
			return 0, false
		}
		return int64(v), true
	case int64:
		if v <= 0 {
			return 0, false
		}
		return v, true
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v != math.Trunc(v) {
			return 0, false
		}
		return int64(v), true
	case json.Number:
		cents, err := v.Int64()
		if err != nil || cents <= 0 {
			return 0, false
		}
		return cents, true
	default:
		return 0, false
	}
}

func snapshotDecimalCents(snapshot map[string]any, key string) (int64, bool) {
	if snapshot == nil {
		return 0, false
	}
	raw, _ := snapshot[key].(string)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	if strings.Contains(raw, ".") {
		raw = strings.TrimRight(raw, "0")
		raw = strings.TrimRight(raw, ".")
	}
	cents, _, err := parseUSDCents(raw)
	if err != nil || cents <= 0 {
		return 0, false
	}
	return cents, true
}
