package telegram

import (
	"context"
	"strings"
	"testing"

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
	h.keys.listed = []service.APIKey{{Name: "laptop", Status: service.StatusActive, Key: fullKey}}
	replies := h.svc.Handle(context.Background(), messageUpdate(42, "en", "/keys"))
	require.Contains(t, replies[0].Text, maskKey(fullKey))
	require.NotContains(t, replies[0].Text, fullKey)
	require.Empty(t, replies[0].Buttons)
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
	require.Contains(t, replies[0].Text, "not created automatically")
	require.Len(t, replies, 1)
	requireCopy(t, replies[0], "Copy", testUSDTAddress)
	require.NotEqual(t, replies[0].Text, replies[0].Buttons[0][0].CopyText)
	require.Empty(t, h.keys.created)
	require.Zero(t, h.topups.confirms)
	require.Len(t, h.topups.invoices, 1)
	invoice := h.topups.invoices[0]
	require.Equal(t, h.users.created[0].ID, invoice.UserID)
	require.InDelta(t, 10, invoice.BalanceCredit, 0.001)
	require.Equal(t, "10", invoice.CryptoAmount)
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

type fakeKeys struct {
	created []service.CreateAPIKeyRequest
	key     string
	listed  []service.APIKey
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

func requireCopy(t *testing.T, reply Reply, label, value string) {
	t.Helper()
	require.Len(t, reply.Buttons, 1)
	require.Len(t, reply.Buttons[0], 1)
	button := reply.Buttons[0][0]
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
}

func (f *fakeTopups) CreateTelegramCryptoInvoice(_ context.Context, in service.TelegramCryptoInvoice) (*service.TelegramCryptoInvoiceResult, error) {
	f.invoices = append(f.invoices, in)
	return &service.TelegramCryptoInvoiceResult{
		OrderID:       4,
		OutTradeNo:    "ref-1",
		BalanceCredit: in.BalanceCredit,
		CryptoAmount:  in.CryptoAmount,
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
