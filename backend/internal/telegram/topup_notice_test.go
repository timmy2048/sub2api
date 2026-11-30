package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type fakeSender struct {
	chats []int64
	texts []string
	err   error
}

func (f *fakeSender) SendMessage(_ context.Context, chatID int64, text string, _ [][]Button) error {
	if f.err != nil {
		return f.err
	}
	f.chats = append(f.chats, chatID)
	f.texts = append(f.texts, text)
	return nil
}

func TestTopUpNoticeIsIdempotentAndPrivate(t *testing.T) {
	store := newMemoryStore()
	require.NoError(t, store.Insert(context.Background(), Account{
		UserID: 7, TelegramUserID: 77, Language: langEN,
	}))
	notices := &topUpNotices{}
	sender := &fakeSender{}
	credit := topUpCredit{OrderID: 4, UserID: 7, USDCents: 1050, Chain: "ethereum", OutTradeNo: "T1"}

	require.NoError(t, deliverTopUpNotice(context.Background(), notices, store, sender, credit))
	require.NoError(t, deliverTopUpNotice(context.Background(), notices, store, sender, credit))
	require.Equal(t, []int64{77}, sender.chats)
	require.Len(t, sender.texts, 1)
	require.Contains(t, sender.texts[0], "Top-up credited: 10.50 USD")
	require.Contains(t, sender.texts[0], "Ethereum")
	require.Contains(t, sender.texts[0], "T1")
	require.NotContains(t, sender.texts[0], "0x")
}

func TestTopUpNoticeUsesAccountLanguage(t *testing.T) {
	store := newMemoryStore()
	require.NoError(t, store.Insert(context.Background(), Account{
		UserID: 8, TelegramUserID: 88, Language: langZHHant,
	}))
	require.NoError(t, store.Insert(context.Background(), Account{
		UserID: 9, TelegramUserID: 99, Language: langRU,
	}))
	zh := &fakeSender{}
	require.NoError(t, deliverTopUpNotice(context.Background(), &topUpNotices{}, store, zh, topUpCredit{
		OrderID: 1, UserID: 8, USDCents: 200, Chain: "bsc", OutTradeNo: "ZH",
	}))
	require.Contains(t, zh.texts[0], "儲值已入帳：2.00 USD")
	require.Contains(t, zh.texts[0], "BNB Chain")
	ru := &fakeSender{}
	require.NoError(t, deliverTopUpNotice(context.Background(), &topUpNotices{}, store, ru, topUpCredit{
		OrderID: 2, UserID: 9, USDCents: 200, Chain: "polygon", OutTradeNo: "RU",
	}))
	require.Contains(t, ru.texts[0], "Пополнение зачислено: 2.00 USD")
	require.Contains(t, ru.texts[0], "Polygon")
}

func TestTopUpNoticeSkipsUnknownAccount(t *testing.T) {
	sender := &fakeSender{}
	notices := &topUpNotices{}
	require.NoError(t, deliverTopUpNotice(context.Background(), notices, newMemoryStore(), sender, topUpCredit{
		OrderID: 3, UserID: 404, USDCents: 100, Chain: "ethereum",
	}))
	require.Empty(t, sender.texts)
	require.NoError(t, deliverTopUpNotice(context.Background(), notices, newMemoryStore(), sender, topUpCredit{
		OrderID: 3, UserID: 404, USDCents: 100, Chain: "ethereum",
	}))
	require.Empty(t, sender.texts)
}

func TestTopUpNoticeRetriesAfterSendFailure(t *testing.T) {
	store := newMemoryStore()
	require.NoError(t, store.Insert(context.Background(), Account{
		UserID: 5, TelegramUserID: 55, Language: langEN,
	}))
	notices := &topUpNotices{}
	sender := &fakeSender{err: errors.New("telegram unavailable")}
	credit := topUpCredit{OrderID: 9, UserID: 5, USDCents: 100, Chain: "ethereum", OutTradeNo: "R"}
	require.Error(t, deliverTopUpNotice(context.Background(), notices, store, sender, credit))
	sender.err = nil
	require.NoError(t, deliverTopUpNotice(context.Background(), notices, store, sender, credit))
	require.Len(t, sender.texts, 1)
}
