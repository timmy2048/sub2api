package telegram

import (
	"context"
	"fmt"
	"strings"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	sujinpay "github.com/timmy2048/sujinai-site/payment"
)

// testUSDTAddress is a synthetic 0x address. It is not a receive address.
const testUSDTAddress = "0x0000000000000000000000000000000000000001"

func TestBrandCodePoints(t *testing.T) {
	runes := []rune("素槿")
	require.Equal(t, []rune{'\u7D20', '\u69FF'}, runes)
	require.Contains(t, Brand, "素槿 (SuJin AI)")
}

func TestGroupChatDoesNotCreateAccount(t *testing.T) {
	h := newHarness(t)
	update := messageUpdate(42, "ru", "/start")
	update.Message.ChatType = "group"
	require.Empty(t, h.svc.Handle(context.Background(), update))
	require.Empty(t, h.users.created)
}

func TestStartCreatesOneRussianAccountAndRecognizesReturn(t *testing.T) {
	h := newHarness(t)
	first := h.svc.Handle(context.Background(), messageUpdate(42, "ru", "/start"))
	require.Len(t, h.users.created, 1)
	require.Equal(t, []int64{5}, h.users.created[0].AllowedGroups)
	require.Equal(t, service.SignupSourceTelegram, h.users.created[0].SignupSource)
	require.Equal(t, service.WebsitePasswordDisabledHash, h.users.created[0].PasswordHash)
	require.True(t, h.users.created[0].RestrictPublicGroups)
	require.Equal(t, "tg-42"+service.TelegramSyntheticEmailDomain, h.users.created[0].Email)
	require.Contains(t, first[0].Text, "素槿 (SuJin AI)")
	require.Contains(t, first[0].Text, "баланс")

	second := h.svc.Handle(context.Background(), messageUpdate(42, "en", "/start"))
	require.Len(t, h.users.created, 1)
	require.Contains(t, second[0].Text, "баланс")
}

func TestLanguageSwitchDoesNotChangeBalanceOrBilling(t *testing.T) {
	h := newHarness(t)
	h.svc.Handle(context.Background(), messageUpdate(7, "ru", "/start"))
	h.users.byID[h.users.created[0].ID].Balance = 12.5

	replies := h.svc.Handle(context.Background(), callbackUpdate(7, "l:zh-Hant"))
	require.Contains(t, replies[0].Text, "介面語言已更改")
	require.Equal(t, 12.5, h.users.byID[h.users.created[0].ID].Balance)
	require.Empty(t, h.keys.created)
	require.Empty(t, h.topups.invoices)
	require.Zero(t, h.topups.confirms)

	balance := h.svc.Handle(context.Background(), messageUpdate(7, "ru", "/balance"))
	require.Contains(t, balance[0].Text, "餘額")
	require.Contains(t, balance[0].Text, "12.50")
}

func TestSimplifiedChineseIsNotALanguage(t *testing.T) {
	h := newHarness(t)
	h.svc.Handle(context.Background(), messageUpdate(8, "zh-Hans", "/start"))
	replies := h.svc.Handle(context.Background(), messageUpdate(8, "zh-CN", "/balance"))
	require.Contains(t, replies[0].Text, "Баланс")

	fallback := h.svc.Handle(context.Background(), callbackUpdate(8, "l:zh-Hans"))
	require.Contains(t, fallback[0].Text, "Язык интерфейса")
}

func TestCreateKeyUsesExclusiveGroup(t *testing.T) {
	h := newHarness(t)
	h.keys.key = "sk-created-visible-once"
	h.svc.Handle(context.Background(), messageUpdate(9, "en", "/start"))
	h.svc.Handle(context.Background(), messageUpdate(9, "en", "/newkey"))
	replies := h.svc.Handle(context.Background(), messageUpdate(9, "en", "laptop"))
	require.Contains(t, replies[0].Text, "sk-created-visible-once")
	require.Len(t, h.keys.created, 1)
	require.NotNil(t, h.keys.created[0].GroupID)
	require.Equal(t, int64(5), *h.keys.created[0].GroupID)
	require.Equal(t, "laptop", h.keys.created[0].Name)
	require.Len(t, replies, 1)
	requireCopy(t, replies[0], "Copy", "sk-created-visible-once")
}

func TestCreateKeyCopyButtonUsesFullKeyInEachLanguage(t *testing.T) {
	const fullKey = "sk-created-visible-once"
	cases := []struct {
		language string
		label    string
	}{
		{language: "ru", label: "Копировать"},
		{language: "en", label: "Copy"},
		{language: "zh-Hant", label: "複製"},
	}
	for i, tc := range cases {
		h := newHarness(t)
		h.keys.key = fullKey
		userID := int64(30 + i)
		h.svc.Handle(context.Background(), messageUpdate(userID, tc.language, "/start"))
		h.svc.Handle(context.Background(), messageUpdate(userID, tc.language, "/newkey"))
		replies := h.svc.Handle(context.Background(), messageUpdate(userID, tc.language, "phone"))
		require.Len(t, replies, 1)
		require.Contains(t, replies[0].Text, fullKey)
		requireCopy(t, replies[0], tc.label, fullKey)
		require.NotEqual(t, maskKey(fullKey), replies[0].Buttons[0][0].CopyText)
	}
}

func TestCreateKeyLongerThanCopyLimitUsesMonospaceMessage(t *testing.T) {
	h := newHarness(t)
	fullKey := "sk-" + strings.Repeat("a", telegramCopyTextLimit)
	h.keys.key = fullKey
	h.svc.Handle(context.Background(), messageUpdate(41, "en", "/start"))
	h.svc.Handle(context.Background(), messageUpdate(41, "en", "/newkey"))
	replies := h.svc.Handle(context.Background(), messageUpdate(41, "en", "desktop"))
	require.Len(t, replies, 2)
	require.Contains(t, replies[0].Text, fullKey)
	require.Empty(t, replies[0].Buttons)
	require.Equal(t, "HTML", replies[1].ParseMode)
	require.Equal(t, "<code>"+fullKey+"</code>", replies[1].Text)
	require.NotContains(t, replies[1].Text, "Save it now")
	require.Empty(t, replies[1].Buttons)
}

func TestKeyListStaysMaskedWithoutCopyButton(t *testing.T) {
	h := newHarness(t)
	const fullKey = "sk-created-visible-once"
	h.svc.Handle(context.Background(), messageUpdate(42, "en", "/start"))
	h.keys.listed = []service.APIKey{{
		ID:     7,
		UserID: h.users.created[0].ID,
		Name:   "laptop",
		Status: service.StatusActive,
		Key:    fullKey,
	}}
	replies := h.svc.Handle(context.Background(), messageUpdate(42, "en", "/keys"))
	require.Contains(t, replies[0].Text, maskKey(fullKey))
	require.NotContains(t, replies[0].Text, fullKey)
	require.Equal(t, []string{"k:7"}, buttonData(replies[0]))
	require.Equal(t, text("en", "btn_delete_key", "laptop"), replies[0].Buttons[0][0].Text)
	require.Empty(t, replies[0].Buttons[0][0].CopyText)
	require.NotContains(t, replies[0].Buttons[0][0].Text, fullKey)
	require.LessOrEqual(t, len(replies[0].Buttons[0][0].Data), 64)
}

func TestWebsiteUSDTAssetsUseOneToOneTerms(t *testing.T) {
	t.Setenv("SUJIN_USDT_RECEIVE_ADDRESS", testUSDTAddress)
	assets := websiteUSDTAssets()
	require.Len(t, assets, 3)
	require.Equal(t, []string{"usdt-ethereum", "usdt-bsc", "usdt-polygon"}, []string{assets[0].ID, assets[1].ID, assets[2].ID})
	require.Equal(t, []string{"Ethereum", "BNB Chain", "Polygon"}, []string{assets[0].Network, assets[1].Network, assets[2].Network})
	require.Equal(t, []string{sujinpay.ChainEthereum, sujinpay.ChainBSC, sujinpay.ChainPolygon}, []string{assets[0].Chain, assets[1].Chain, assets[2].Chain})
	require.Equal(t, []int32{6, 18, 6}, []int32{assets[0].Decimals, assets[1].Decimals, assets[2].Decimals})
	for _, asset := range assets {
		require.Equal(t, "USDT", asset.Label)
		require.True(t, asset.BalancePerUnit.Equal(decimal.NewFromInt(1)))
		require.Equal(t, testUSDTAddress, asset.Address)
	}
	t.Setenv("SUJIN_USDT_RECEIVE_ADDRESS", "TNotAnEVMAddress")
	require.Empty(t, websiteUSDTAssets())
}

func TestTopUpStaysClosedWithoutWebsiteAddress(t *testing.T) {
	h := newHarness(t)
	t.Setenv("SUJIN_USDT_RECEIVE_ADDRESS", "")
	t.Setenv("TELEGRAM_CRYPTO_ASSETS", `[{"id":"asset-a","label":"label-a","network":"net-a","address":"addr-a","balance_per_unit":"2","decimals":0}]`)
	replies := h.svc.Handle(context.Background(), messageUpdate(11, "zh-Hant", "/topup"))
	require.Contains(t, replies[0].Text, "儲值尚未開放")
	require.Empty(t, h.topups.invoices)
	require.Empty(t, replies[0].Buttons)
}

func TestTopUpOffersWebsiteUSDTChains(t *testing.T) {
	h := newHarness(t)
	t.Setenv("SUJIN_USDT_RECEIVE_ADDRESS", testUSDTAddress)
	h.svc.Handle(context.Background(), messageUpdate(11, "en", "/start"))
	replies := h.svc.Handle(context.Background(), messageUpdate(11, "en", "/topup"))
	require.Len(t, replies[0].Buttons, 3)
	require.Equal(t, "USDT · Ethereum", replies[0].Buttons[0][0].Text)
	require.Equal(t, "a:usdt-ethereum", replies[0].Buttons[0][0].Data)
	require.Equal(t, "USDT · BNB Chain", replies[0].Buttons[1][0].Text)
	require.Equal(t, "a:usdt-bsc", replies[0].Buttons[1][0].Data)
	require.Equal(t, "USDT · Polygon", replies[0].Buttons[2][0].Text)
	require.Equal(t, "a:usdt-polygon", replies[0].Buttons[2][0].Data)
	require.NotContains(t, replies[0].Text, "label-a")
}

func TestTopUpDoesNotCreateKeyOrCreditBeforeConfirmation(t *testing.T) {
	h := newHarness(t)
	t.Setenv("SUJIN_USDT_RECEIVE_ADDRESS", testUSDTAddress)
	h.svc.Handle(context.Background(), messageUpdate(11, "en", "/start"))
	h.svc.Handle(context.Background(), callbackUpdate(11, "a:usdt-ethereum"))
	replies := h.svc.Handle(context.Background(), messageUpdate(11, "en", "10"))
	require.Contains(t, replies[0].Text, testUSDTAddress)
	require.Contains(t, replies[0].Text, "Ethereum")
	require.Contains(t, replies[0].Text, "ref-1")
	require.Contains(t, replies[0].Text, "10.00")
	require.Contains(t, replies[0].Text, "within 30 minutes")
	require.Contains(t, replies[0].Text, "not created automatically")
	require.Len(t, replies, 1)
	requireCopyAt(t, replies[0], 0, "Copy amount", "10.00")
	requireCopyAt(t, replies[0], 1, "Copy address", testUSDTAddress)
	require.NotEqual(t, replies[0].Text, replies[0].Buttons[0][0].CopyText)
	require.Empty(t, h.keys.created)
	require.Zero(t, h.topups.confirms)
	require.Len(t, h.topups.invoices, 1)
	invoice := h.topups.invoices[0]
	require.Equal(t, h.users.created[0].ID, invoice.UserID)
	require.InDelta(t, 10, invoice.BalanceCredit, 0.001)
	require.Equal(t, "10.00", invoice.CryptoAmount)
	require.Equal(t, "usdt-ethereum", invoice.AssetID)
	require.Equal(t, "USDT", invoice.AssetLabel)
	require.Equal(t, "Ethereum", invoice.Network)
	require.Equal(t, sujinpay.ChainEthereum, invoice.Chain)
	require.Equal(t, testUSDTAddress, invoice.Address)
}

func TestStartPayloadAndBindCommandStayOnSeparateAccounts(t *testing.T) {
	h := newHarness(t)
	code := "0123456789abcdef0123456789abcdef"
	started := h.svc.Handle(context.Background(), messageUpdate(42, "en", "/start "+code))
	require.Len(t, h.users.created, 1)
	require.Equal(t, service.SignupSourceTelegram, h.users.created[0].SignupSource)
	require.Equal(t, "tg-42"+service.TelegramSyntheticEmailDomain, h.users.created[0].Email)
	require.Contains(t, started[0].Text, "素槿 (SuJin AI)")
	require.NotContains(t, started[0].Text, "/bind")

	bound := h.svc.Handle(context.Background(), messageUpdate(42, "en", "/bind "+code))
	require.Len(t, h.users.created, 1)
	require.NotContains(t, bound[0].Text, "/bind")
	require.Contains(t, bound[0].Text, "/balance")
}

func TestTopUpShowsReservedPayableAmount(t *testing.T) {
	cases := []struct {
		language    string
		amountCopy  string
		addressCopy string
		deadline    string
	}{
		{language: "en", amountCopy: "Copy amount", addressCopy: "Copy address", deadline: "within 30 minutes"},
		{language: "ru", amountCopy: "Копировать сумму", addressCopy: "Копировать адрес", deadline: "в течение 30 минут"},
		{language: "zh-Hant", amountCopy: "複製金額", addressCopy: "複製地址", deadline: "30 分鐘"},
	}
	for i, tc := range cases {
		h := newHarness(t)
		h.topups.reserved = "9.99"
		t.Setenv("SUJIN_USDT_RECEIVE_ADDRESS", testUSDTAddress)
		userID := int64(70 + i)
		h.svc.Handle(context.Background(), messageUpdate(userID, tc.language, "/start"))
		h.svc.Handle(context.Background(), callbackUpdate(userID, "a:usdt-ethereum"))
		replies := h.svc.Handle(context.Background(), messageUpdate(userID, tc.language, "10"))
		require.Len(t, replies, 1)
		require.Contains(t, replies[0].Text, "9.99")
		require.Contains(t, replies[0].Text, tc.deadline)
		require.NotContains(t, replies[0].Text, "10.00")
		requireCopyAt(t, replies[0], 0, tc.amountCopy, "9.99")
		requireCopyAt(t, replies[0], 1, tc.addressCopy, testUSDTAddress)
		require.InDelta(t, 10, h.topups.invoices[0].BalanceCredit, 0.001)
	}
}

func TestTopUpBusySlotTellsUserToWait(t *testing.T) {
	h := newHarness(t)
	h.topups.err = infraerrors.Conflict(sujinpay.USDTAmountBusyReason, "usdt_amount_busy")
	t.Setenv("SUJIN_USDT_RECEIVE_ADDRESS", testUSDTAddress)
	h.svc.Handle(context.Background(), messageUpdate(80, "en", "/start"))
	h.svc.Handle(context.Background(), callbackUpdate(80, "a:usdt-polygon"))
	replies := h.svc.Handle(context.Background(), messageUpdate(80, "en", "10"))
	require.Contains(t, replies[0].Text, "Wait, or choose another amount")
	require.Empty(t, replies[0].Buttons)

	h = newHarness(t)
	h.topups.err = infraerrors.BadRequest("AMOUNT_TOO_SMALL", "amount is below the 1.00 USD minimum")
	t.Setenv("SUJIN_USDT_RECEIVE_ADDRESS", testUSDTAddress)
	h.svc.Handle(context.Background(), messageUpdate(81, "zh-Hant", "/start"))
	h.svc.Handle(context.Background(), callbackUpdate(81, "a:usdt-bsc"))
	replies = h.svc.Handle(context.Background(), messageUpdate(81, "zh-Hant", "0.50"))
	require.Contains(t, replies[0].Text, "太小")
}

func TestDeleteKeyAsksForConfirmation(t *testing.T) {
	h := newHarness(t)
	ownerID := startWithKeys(t, h, 42, "en", ownedKey(7, 0, "laptop", "sk-created-visible-once"))
	h.keys.listed = append(h.keys.listed, ownedKey(8, ownerID, "phone", "sk-phone-visible-once"))

	replies := h.svc.Handle(context.Background(), callbackUpdate(42, "k:7"))
	require.Equal(t, text("en", "key_delete_confirm", "laptop"), replies[0].Text)
	require.Contains(t, replies[0].Text, "immediately")
	require.Equal(t, []string{"ky:7", "kx"}, buttonData(replies[0]))
	require.Equal(t, "Confirm", replies[0].Buttons[0][0].Text)
	require.Equal(t, "Cancel", replies[0].Buttons[0][1].Text)
	require.NotContains(t, replies[0].Text, "sk-created-visible-once")
	require.Empty(t, replies[0].Buttons[0][0].CopyText)
	require.Empty(t, h.keys.deleteCalls)
	require.Len(t, h.keys.listed, 2)
}

func TestDeleteKeyCancelKeepsTheKey(t *testing.T) {
	h := newHarness(t)
	startWithKeys(t, h, 42, "en", ownedKey(7, 0, "laptop", "sk-created-visible-once"))

	h.svc.Handle(context.Background(), callbackUpdate(42, "k:7"))
	replies := h.svc.Handle(context.Background(), callbackUpdate(42, "kx"))
	require.Contains(t, replies[0].Text, "Cancelled.")
	require.Contains(t, replies[0].Text, "API keys:")
	require.Contains(t, replies[0].Text, "laptop")
	require.Equal(t, []string{"k:7"}, buttonData(replies[0]))
	require.Empty(t, h.keys.deleteCalls)
	require.Equal(t, int64(7), h.keys.listed[0].ID)
}

func TestDeleteKeyRemovesOwnedKey(t *testing.T) {
	h := newHarness(t)
	ownerID := startWithKeys(t, h, 42, "en", ownedKey(7, 0, "laptop", "sk-created-visible-once"))
	h.keys.listed = append(h.keys.listed, ownedKey(8, ownerID, "phone", "sk-phone-visible-once"))

	replies := h.svc.Handle(context.Background(), callbackUpdate(42, "ky:7"))
	require.Contains(t, replies[0].Text, text("en", "key_deleted"))
	require.Contains(t, replies[0].Text, "phone")
	require.NotContains(t, replies[0].Text, "laptop")
	require.NotContains(t, replies[0].Text, "sk-created-visible-once")
	require.Equal(t, []string{"k:8"}, buttonData(replies[0]))
	require.Equal(t, []keyDeleteCall{{ID: 7, UserID: ownerID}}, h.keys.deleteCalls)
	require.NotEqual(t, int64(42), ownerID)
	require.Equal(t, []int64{8}, []int64{h.keys.listed[0].ID})
}

func TestDeleteKeyFlowUsesSelectedLanguage(t *testing.T) {
	for i, lang := range []string{"ru", "en", "zh-Hant"} {
		h := newHarness(t)
		userID := int64(50 + i)
		ownerID := startWithKeys(t, h, userID, lang, ownedKey(3, 0, "laptop", "sk-created-visible-once"))

		ask := h.svc.Handle(context.Background(), callbackUpdate(userID, "k:3"))
		require.Equal(t, text(lang, "key_delete_confirm", "laptop"), ask[0].Text)
		require.Equal(t, text(lang, "btn_confirm"), ask[0].Buttons[0][0].Text)
		require.Equal(t, text(lang, "btn_cancel"), ask[0].Buttons[0][1].Text)

		done := h.svc.Handle(context.Background(), callbackUpdate(userID, "ky:3"))
		require.Contains(t, done[0].Text, text(lang, "key_deleted"))
		require.Contains(t, done[0].Text, text(lang, "keys_empty"))
		require.Empty(t, done[0].Buttons)
		require.Equal(t, ownerID, h.keys.deleteCalls[0].UserID)
	}
}

func TestDeleteKeyRefusesAnotherUsersKey(t *testing.T) {
	h := newHarness(t)
	ownerID := startWithKeys(t, h, 42, "en", ownedKey(7, 0, "laptop", "sk-created-visible-once"))
	const foreignKey = "sk-foreign-secret-value"
	h.keys.foreign = []service.APIKey{{
		ID:     99,
		UserID: ownerID + 50,
		Name:   "secret-name",
		Status: service.StatusActive,
		Key:    foreignKey,
	}}

	ask := h.svc.Handle(context.Background(), callbackUpdate(42, "k:99"))
	require.Contains(t, ask[0].Text, text("en", "key_delete_unavailable"))
	require.Contains(t, ask[0].Text, "laptop")
	require.NotContains(t, ask[0].Text, "secret-name")
	require.NotContains(t, ask[0].Text, foreignKey)
	require.Equal(t, []string{"k:7"}, buttonData(ask[0]))
	require.NotContains(t, buttonData(ask[0]), "ky:99")
	require.Empty(t, h.keys.deleteCalls)

	denied := h.svc.Handle(context.Background(), callbackUpdate(42, "ky:99"))
	require.Contains(t, denied[0].Text, text("en", "key_delete_forbidden"))
	require.NotContains(t, denied[0].Text, text("en", "key_deleted"))
	require.NotContains(t, denied[0].Text, "secret-name")
	require.NotContains(t, denied[0].Text, foreignKey)
	require.Contains(t, denied[0].Text, "laptop")
	require.Equal(t, []keyDeleteCall{{ID: 99, UserID: ownerID}}, h.keys.deleteCalls)
	require.Equal(t, int64(99), h.keys.foreign[0].ID)
	require.Equal(t, int64(7), h.keys.listed[0].ID)
}

func TestDeleteKeyMissingIsGraceful(t *testing.T) {
	h := newHarness(t)
	ownerID := startWithKeys(t, h, 42, "ru", ownedKey(7, 0, "laptop", "sk-created-visible-once"))

	replies := h.svc.Handle(context.Background(), callbackUpdate(42, "ky:404"))
	require.Contains(t, replies[0].Text, text("ru", "key_delete_missing"))
	require.Contains(t, replies[0].Text, "laptop")
	require.NotContains(t, replies[0].Text, text("ru", "key_deleted"))
	require.Equal(t, []keyDeleteCall{{ID: 404, UserID: ownerID}}, h.keys.deleteCalls)
	require.Equal(t, int64(7), h.keys.listed[0].ID)

	h.keys.deleteCalls = nil
	for _, data := range []string{"k:", "k:0", "k:-1", "k:abc", "ky:", "ky:0", "ky:-2", "ky:999999999999999999999"} {
		got := h.svc.Handle(context.Background(), callbackUpdate(42, data))
		require.Contains(t, got[0].Text, text("ru", "error"), data)
		require.Empty(t, got[0].Buttons, data)
	}
	require.Empty(t, h.keys.deleteCalls)
	require.Equal(t, int64(7), h.keys.listed[0].ID)
}

func TestDeleteKeyUnexpectedErrorDoesNotClaimSuccess(t *testing.T) {
	h := newHarness(t)
	ownerID := startWithKeys(t, h, 42, "zh-Hant", ownedKey(7, 0, "laptop", "sk-created-visible-once"))
	h.keys.deleteErr = infraerrors.InternalServer("DELETE_FAILED", "delete failed")

	replies := h.svc.Handle(context.Background(), callbackUpdate(42, "ky:7"))
	require.Contains(t, replies[0].Text, text("zh-Hant", "error"))
	require.NotContains(t, replies[0].Text, text("zh-Hant", "key_deleted"))
	require.Equal(t, int64(7), h.keys.listed[0].ID)
	require.Equal(t, ownerID, h.keys.deleteCalls[0].UserID)
}

func TestDeleteKeyMessagesExistInBotLanguages(t *testing.T) {
	keys := []string{
		"btn_delete_key",
		"btn_confirm",
		"key_delete_confirm",
		"key_deleted",
		"key_delete_missing",
		"key_delete_forbidden",
		"key_delete_unavailable",
	}
	for _, lang := range []string{langRU, langEN, langZHHant} {
		for _, key := range keys {
			require.NotEmpty(t, messages[lang][key], lang+" "+key)
		}
		require.Contains(t, messages[lang]["key_delete_confirm"], "%s")
	}
	require.Equal(t, "Подтвердить", messages[langRU]["btn_confirm"])
	require.Equal(t, "Confirm", messages[langEN]["btn_confirm"])
	require.Equal(t, "確認", messages[langZHHant]["btn_confirm"])
	require.Contains(t, messages[langZHHant]["key_delete_confirm"], "刪除")
	require.Contains(t, messages[langZHHant]["key_delete_confirm"], "立即")
	require.Contains(t, messages[langZHHant]["btn_delete_key"], "刪除")
	for _, simplified := range []string{"删", "钥", "确", "认", "户", "这", "个"} {
		for _, key := range keys {
			require.NotContains(t, messages[langZHHant][key], simplified, key)
		}
	}
	require.Equal(t, len(messages[langRU]), len(messages[langEN]))
	require.Equal(t, len(messages[langRU]), len(messages[langZHHant]))
	for key := range messages[langRU] {
		require.NotEmpty(t, messages[langEN][key], "en "+key)
		require.NotEmpty(t, messages[langZHHant][key], "zh-Hant "+key)
	}
	_, hasHans := messages["zh-Hans"]
	require.False(t, hasHans)
	_, hasCN := messages["zh-CN"]
	require.False(t, hasCN)
}

func TestConfirmOrderDoesNotCreateKey(t *testing.T) {
	h := newHarness(t)
	err := h.svc.ConfirmOrder(context.Background(), 4, "tx-1")
	require.NoError(t, err)
	require.Equal(t, 1, h.topups.confirms)
	require.Empty(t, h.keys.created)
	require.Empty(t, h.users.created)
}

type harness struct {
	svc    *Service
	users  *fakeUsers
	keys   *fakeKeys
	topups *fakeTopups
	store  *memoryStore
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	users := &fakeUsers{byID: map[int64]*service.User{}, nextID: 100}
	keys := &fakeKeys{}
	topups := &fakeTopups{}
	store := newMemoryStore()
	groups := &fakeGroups{byID: map[int64]Group{
		5: {ID: 5, Name: DefaultGroupName, Exclusive: true, Active: true},
	}, byName: map[string]Group{
		DefaultGroupName: {ID: 5, Name: DefaultGroupName, Exclusive: true, Active: true},
	}}
	cfg := Config{
		Enabled:  true,
		Group:    GroupConfig{Name: DefaultGroupName},
		OrderTTL: defaultOrderTTL,
	}
	svc := newService(users, keys, &fakeUsage{}, topups, store, groups, cfg, fixedDefaults{concurrency: 5})
	return &harness{
		svc:    svc,
		users:  users,
		keys:   keys,
		topups: topups,
		store:  store,
	}
}

func messageUpdate(userID int64, language, text string) Update {
	return Update{Message: &IncomingMessage{Identity: Identity{UserID: userID, ChatID: userID, ChatType: "private", LanguageCode: language}, Text: text}}
}

func callbackUpdate(userID int64, data string) Update {
	return Update{Callback: &IncomingCallback{Identity: Identity{UserID: userID, ChatID: userID, ChatType: "private"}, ID: "cb", Data: data}}
}

type fakeUsers struct {
	created []*service.User
	byID    map[int64]*service.User
	nextID  int64
}

func (f *fakeUsers) Create(_ context.Context, user *service.User) error {
	f.nextID++
	user.ID = f.nextID
	cloned := *user
	f.created = append(f.created, &cloned)
	f.byID[user.ID] = user
	return nil
}

func (f *fakeUsers) GetByID(_ context.Context, id int64) (*service.User, error) {
	user, ok := f.byID[id]
	if !ok {
		return nil, service.ErrUserNotFound
	}
	return user, nil
}

func (f *fakeUsers) GetByEmail(_ context.Context, email string) (*service.User, error) {
	for _, user := range f.byID {
		if user.Email == email {
			return user, nil
		}
	}
	return nil, service.ErrUserNotFound
}

type keyDeleteCall struct {
	ID     int64
	UserID int64
}

type fakeKeys struct {
	created     []service.CreateAPIKeyRequest
	key         string
	listed      []service.APIKey
	foreign     []service.APIKey
	deleteCalls []keyDeleteCall
	deleteErr   error
}

func (f *fakeKeys) Create(_ context.Context, userID int64, req service.CreateAPIKeyRequest) (*service.APIKey, error) {
	f.created = append(f.created, req)
	key := f.key
	if key == "" {
		key = "sk-created"
	}
	return &service.APIKey{ID: int64(len(f.created)), UserID: userID, Name: req.Name, Key: key, GroupID: req.GroupID, Status: service.StatusActive}, nil
}

func (f *fakeKeys) List(context.Context, int64, pagination.PaginationParams, service.APIKeyListFilters) ([]service.APIKey, *pagination.PaginationResult, error) {
	return f.listed, &pagination.PaginationResult{}, nil
}

func (f *fakeKeys) Delete(_ context.Context, id int64, userID int64) error {
	f.deleteCalls = append(f.deleteCalls, keyDeleteCall{ID: id, UserID: userID})
	if idx := keyIndex(f.listed, id); idx >= 0 {
		owner := f.listed[idx].UserID
		if owner != 0 && owner != userID {
			return service.ErrInsufficientPerms
		}
		if f.deleteErr != nil {
			return f.deleteErr
		}
		f.listed = append(f.listed[:idx], f.listed[idx+1:]...)
		return nil
	}
	if idx := keyIndex(f.foreign, id); idx >= 0 {
		if f.foreign[idx].UserID != userID {
			return service.ErrInsufficientPerms
		}
		if f.deleteErr != nil {
			return f.deleteErr
		}
		f.foreign = append(f.foreign[:idx], f.foreign[idx+1:]...)
		return nil
	}
	return fmt.Errorf("get api key: %w", service.ErrAPIKeyNotFound)
}

func keyIndex(keys []service.APIKey, id int64) int {
	for i := range keys {
		if keys[i].ID == id {
			return i
		}
	}
	return -1
}

func ownedKey(id, userID int64, name, key string) service.APIKey {
	return service.APIKey{ID: id, UserID: userID, Name: name, Status: service.StatusActive, Key: key}
}

func startWithKeys(t *testing.T, h *harness, telegramUserID int64, language string, keys ...service.APIKey) int64 {
	t.Helper()
	h.svc.Handle(context.Background(), messageUpdate(telegramUserID, language, "/start"))
	require.NotEmpty(t, h.users.created)
	ownerID := h.users.created[0].ID
	h.keys.listed = append([]service.APIKey(nil), keys...)
	for i := range h.keys.listed {
		if h.keys.listed[i].UserID == 0 {
			h.keys.listed[i].UserID = ownerID
		}
	}
	return ownerID
}

func requireCopy(t *testing.T, reply Reply, label, value string) {
	t.Helper()
	requireCopyAt(t, reply, 0, label, value)
	require.Len(t, reply.Buttons[0], 1)
}

func requireCopyAt(t *testing.T, reply Reply, index int, label, value string) {
	t.Helper()
	require.Len(t, reply.Buttons, 1)
	require.Greater(t, len(reply.Buttons[0]), index)
	button := reply.Buttons[0][index]
	require.Equal(t, label, button.Text)
	require.Equal(t, value, button.CopyText)
	require.Empty(t, button.Data)
	require.NotEqual(t, reply.Text, button.CopyText)
}

type fakeUsage struct{}

func (f *fakeUsage) GetUserDashboardStats(context.Context, int64) (*usagestats.UserDashboardStats, error) {
	return &usagestats.UserDashboardStats{TotalRequests: 2, TotalTokens: 30, TotalActualCost: 1.5, TodayActualCost: 0.25}, nil
}

type fakeTopups struct {
	invoices []service.TelegramCryptoInvoice
	confirms int
	reserved string
	err      error
}

func (f *fakeTopups) CreateTelegramCryptoInvoice(_ context.Context, in service.TelegramCryptoInvoice) (*service.TelegramCryptoInvoiceResult, error) {
	f.invoices = append(f.invoices, in)
	if f.err != nil {
		return nil, f.err
	}
	amount := in.CryptoAmount
	credit := in.BalanceCredit
	if f.reserved != "" {
		amount = f.reserved
		parsed, err := decimal.NewFromString(f.reserved)
		if err != nil {
			return nil, err
		}
		credit, _ = parsed.Float64()
	}
	return &service.TelegramCryptoInvoiceResult{
		OrderID:       4,
		OutTradeNo:    "ref-1",
		BalanceCredit: credit,
		CryptoAmount:  amount,
		AssetLabel:    in.AssetLabel,
		Network:       in.Network,
		Address:       in.Address,
	}, nil
}

func (f *fakeTopups) ConfirmTelegramCryptoInvoice(context.Context, int64, string) error {
	f.confirms++
	return nil
}

type fakeGroups struct {
	byID   map[int64]Group
	byName map[string]Group
}

func (f *fakeGroups) GroupByID(_ context.Context, id int64) (Group, error) {
	group, ok := f.byID[id]
	if !ok {
		return Group{}, errGroupNotFound
	}
	return group, nil
}

func (f *fakeGroups) GroupByName(_ context.Context, name string) (Group, error) {
	group, ok := f.byName[name]
	if !ok {
		return Group{}, errGroupNotFound
	}
	return group, nil
}
