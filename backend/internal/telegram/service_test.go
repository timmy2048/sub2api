package telegram

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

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
	h.svc.Handle(context.Background(), messageUpdate(9, "en", "/start"))
	h.svc.Handle(context.Background(), messageUpdate(9, "en", "/newkey"))
	replies := h.svc.Handle(context.Background(), messageUpdate(9, "en", "laptop"))
	require.Contains(t, replies[0].Text, "sk-created")
	require.Len(t, h.keys.created, 1)
	require.NotNil(t, h.keys.created[0].GroupID)
	require.Equal(t, int64(5), *h.keys.created[0].GroupID)
	require.Equal(t, "laptop", h.keys.created[0].Name)
}

func TestTopUpDoesNotCreateKeyOrCreditBeforeConfirmation(t *testing.T) {
	h := newHarness(t)
	h.svc.Handle(context.Background(), messageUpdate(11, "en", "/start"))
	h.svc.Handle(context.Background(), callbackUpdate(11, "a:asset-a"))
	replies := h.svc.Handle(context.Background(), messageUpdate(11, "en", "10"))
	require.Contains(t, replies[0].Text, "addr-a")
	require.Contains(t, replies[0].Text, "ref-1")
	require.Contains(t, replies[0].Text, "not created automatically")
	require.Empty(t, h.keys.created)
	require.Zero(t, h.topups.confirms)
	require.Len(t, h.topups.invoices, 1)
	require.Equal(t, h.users.created[0].ID, h.topups.invoices[0].UserID)
	require.InDelta(t, 10, h.topups.invoices[0].BalanceCredit, 0.001)
	require.Equal(t, "5", h.topups.invoices[0].CryptoAmount)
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
	assets *memoryAssets
	store  *memoryStore
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	users := &fakeUsers{byID: map[int64]*service.User{}, nextID: 100}
	keys := &fakeKeys{}
	topups := &fakeTopups{}
	store := newMemoryStore()
	assets := newMemoryAssets()
	groups := &fakeGroups{byID: map[int64]Group{
		5: {ID: 5, Name: DefaultGroupName, Exclusive: true, Active: true},
	}, byName: map[string]Group{
		DefaultGroupName: {ID: 5, Name: DefaultGroupName, Exclusive: true, Active: true},
	}}
	cfg := Config{
		Enabled:  true,
		Group:    GroupConfig{Name: DefaultGroupName},
		OrderTTL: defaultOrderTTL,
		Assets: []CryptoAsset{{
			ID:             "asset-a",
			Label:          "label-a",
			Network:        "net-a",
			Address:        "addr-a",
			BalancePerUnit: decimal.RequireFromString("2"),
			Decimals:       0,
		}},
	}
	svc := newService(users, keys, &fakeUsage{}, topups, store, groups, cfg, fixedDefaults{concurrency: 5})
	svc.binder = newMemoryBinder(users, store, assets, time.Now)
	return &harness{
		svc:    svc,
		users:  users,
		keys:   keys,
		topups: topups,
		assets: assets,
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

func (f *fakeUsers) AddBalanceFrom(_ context.Context, sourceID, targetID int64) error {
	source := f.byID[sourceID]
	target := f.byID[targetID]
	if source == nil || target == nil {
		return service.ErrUserNotFound
	}
	target.Balance += source.Balance
	target.FrozenBalance += source.FrozenBalance
	source.Balance = 0
	source.FrozenBalance = 0
	return nil
}

func (f *fakeUsers) DeleteUser(_ context.Context, id int64) error {
	if _, ok := f.byID[id]; !ok {
		return service.ErrUserNotFound
	}
	delete(f.byID, id)
	return nil
}

func (f *fakeUsers) CopyGroups(_ context.Context, sourceID, targetID, extraGroupID int64) error {
	target := f.byID[targetID]
	if target == nil {
		return service.ErrUserNotFound
	}
	merged := append([]int64{}, target.AllowedGroups...)
	seen := map[int64]struct{}{}
	for _, id := range merged {
		seen[id] = struct{}{}
	}
	add := func(id int64) {
		if id <= 0 {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		merged = append(merged, id)
	}
	if source := f.byID[sourceID]; source != nil {
		for _, id := range source.AllowedGroups {
			add(id)
		}
	}
	add(extraGroupID)
	target.AllowedGroups = merged
	return nil
}

func (f *fakeUsers) GrantGroup(_ context.Context, userID, groupID int64) error {
	if groupID <= 0 {
		return nil
	}
	user := f.byID[userID]
	if user == nil {
		return service.ErrUserNotFound
	}
	for _, id := range user.AllowedGroups {
		if id == groupID {
			return nil
		}
	}
	user.AllowedGroups = append(user.AllowedGroups, groupID)
	return nil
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
}

func (f *fakeKeys) Create(_ context.Context, userID int64, req service.CreateAPIKeyRequest) (*service.APIKey, error) {
	f.created = append(f.created, req)
	return &service.APIKey{ID: int64(len(f.created)), UserID: userID, Name: req.Name, Key: "sk-created", GroupID: req.GroupID, Status: service.StatusActive}, nil
}

func (f *fakeKeys) List(context.Context, int64, pagination.PaginationParams, service.APIKeyListFilters) ([]service.APIKey, *pagination.PaginationResult, error) {
	return nil, &pagination.PaginationResult{}, nil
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
