package telegram

import (
	"context"
	"errors"
	"sync"
)

// topUpCredit is the website watcher's notice that one Telegram invoice was credited.
type topUpCredit struct {
	OrderID    int64
	UserID     int64
	USDCents   int64
	Chain      string
	OutTradeNo string
}

type messageSender interface {
	SendMessage(ctx context.Context, chatID int64, text string, buttons [][]Button) error
}

// topUpNotices remembers order ids that already produced a private message.
type topUpNotices struct {
	mu   sync.Mutex
	seen map[int64]struct{}
}

func (n *topUpNotices) claim(orderID int64) bool {
	if n == nil || orderID <= 0 {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.seen == nil {
		n.seen = map[int64]struct{}{}
	}
	if _, ok := n.seen[orderID]; ok {
		return false
	}
	n.seen[orderID] = struct{}{}
	return true
}

func (n *topUpNotices) forget(orderID int64) {
	if n == nil || orderID <= 0 {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.seen, orderID)
}

// deliverTopUpNotice sends one private message for a credited invoice.
// A repeated order id does not send again. This does not send email.
func deliverTopUpNotice(ctx context.Context, notices *topUpNotices, store AccountStore, send messageSender, credit topUpCredit) error {
	if !notices.claim(credit.OrderID) || store == nil || send == nil {
		return nil
	}
	account, err := store.FindByUserID(ctx, credit.UserID)
	if err != nil || account == nil || account.TelegramUserID == 0 {
		notices.forget(credit.OrderID)
		if err != nil && !errors.Is(err, errAccountNotFound) {
			return err
		}
		return nil
	}
	if err := send.SendMessage(ctx, account.TelegramUserID, topUpCreditedMessage(account.Language, credit), nil); err != nil {
		notices.forget(credit.OrderID)
		return err
	}
	return nil
}

func topUpCreditedMessage(lang string, credit topUpCredit) string {
	ref := credit.OutTradeNo
	if ref == "" {
		ref = "-"
	}
	amount := formatMoney(float64(credit.USDCents) / 100)
	return text(lang, "topup_credited", amount, chainDisplayName(credit.Chain), ref)
}
