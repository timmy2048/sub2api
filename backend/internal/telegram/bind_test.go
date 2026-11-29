package telegram

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestBindWebsiteUserDoesNotCreateSecondAccount(t *testing.T) {
	h := newHarness(t)
	website := h.addWebsiteUser(7, "person@example.com", 10)

	ticket, err := h.svc.IssueBindCode(context.Background(), website.ID)
	require.NoError(t, err)
	require.Len(t, ticket.Code, 32)
	require.Equal(t, "https://t.me/sujinai_bot?start="+ticket.Code, ticket.DeepLink)

	before := len(h.users.created)
	replies := h.svc.Handle(context.Background(), messageUpdate(42, "ru", "/start "+ticket.Code))
	require.Len(t, h.users.created, before)
	require.Len(t, h.users.byID, 1)
	require.Contains(t, h.users.byID, website.ID)
	require.Contains(t, replies[0].Text, "один счёт")
	require.Equal(t, []string{"m:balance", "m:usage", "m:keys", "m:newkey", "m:topup", "m:lang"}, buttonData(replies[0]))
	require.Contains(t, website.AllowedGroups, int64(5))

	status, err := h.svc.BindStatus(context.Background(), website.ID)
	require.NoError(t, err)
	require.True(t, status.Bound)
	require.Equal(t, int64(42), status.TelegramUserID)

	again := h.svc.Handle(context.Background(), messageUpdate(42, "ru", "/balance"))
	require.Len(t, h.users.created, before)
	require.Len(t, h.users.byID, 1)
	require.Contains(t, again[0].Text, "Баланс")
	require.Contains(t, again[0].Text, "10.00")
}

func TestBindAbsorbsTelegramNativeAccountIntoWebsiteUser(t *testing.T) {
	h := newHarness(t)
	website := h.addWebsiteUser(7, "person@example.com", 10)
	website.FrozenBalance = 0.5
	website.AllowedGroups = []int64{3}
	h.svc.Handle(context.Background(), messageUpdate(42, "en", "/start"))
	require.Len(t, h.users.created, 1)
	nativeID := h.users.created[0].ID
	require.NotEqual(t, website.ID, nativeID)
	h.users.byID[nativeID].Balance = 2.5
	h.users.byID[nativeID].FrozenBalance = 1
	h.assets.addKey(nativeID, "laptop")
	h.assets.addKey(website.ID, "site")
	h.assets.addOrder(nativeID)

	ticket, err := h.svc.IssueBindCode(context.Background(), website.ID)
	require.NoError(t, err)
	before := len(h.users.created)
	replies := h.svc.Handle(context.Background(), messageUpdate(42, "en", "/bind "+ticket.Code))
	require.Len(t, h.users.created, before)
	require.Len(t, h.users.byID, 1)
	_, nativeAlive := h.users.byID[nativeID]
	require.False(t, nativeAlive)
	require.Contains(t, h.users.byID, website.ID)
	require.InDelta(t, 12.5, website.Balance, 0.001)
	require.InDelta(t, 1.5, website.FrozenBalance, 0.001)
	require.Contains(t, website.AllowedGroups, int64(3))
	require.Contains(t, website.AllowedGroups, int64(5))
	require.Contains(t, replies[0].Text, "one account")

	keys, orders := h.assets.snapshot()
	require.Len(t, keys, 2)
	require.Len(t, orders, 1)
	for _, key := range keys {
		require.Equal(t, website.ID, key.UserID)
	}
	require.Equal(t, website.ID, orders[0].UserID)

	status, err := h.svc.BindStatus(context.Background(), website.ID)
	require.NoError(t, err)
	require.Equal(t, int64(42), status.TelegramUserID)

	balance := h.svc.Handle(context.Background(), messageUpdate(42, "en", "/balance"))
	require.Contains(t, balance[0].Text, "12.50")
	require.Len(t, h.users.byID, 1)
}

func TestBindRejectsTelegramAlreadyLinkedToAnotherWebsiteUser(t *testing.T) {
	h := newHarness(t)
	first := h.addWebsiteUser(1, "first@example.com", 4)
	second := h.addWebsiteUser(2, "second@example.com", 8)
	firstTicket, err := h.svc.IssueBindCode(context.Background(), first.ID)
	require.NoError(t, err)
	h.svc.Handle(context.Background(), messageUpdate(42, "ru", "/start "+firstTicket.Code))

	secondTicket, err := h.svc.IssueBindCode(context.Background(), second.ID)
	require.NoError(t, err)
	replies := h.svc.Handle(context.Background(), messageUpdate(42, "ru", "/bind "+secondTicket.Code))
	require.Contains(t, replies[0].Text, "другому")
	require.Len(t, h.users.byID, 2)
	require.Empty(t, h.users.created)

	status, err := h.svc.BindStatus(context.Background(), first.ID)
	require.NoError(t, err)
	require.Equal(t, int64(42), status.TelegramUserID)
	other, err := h.svc.BindStatus(context.Background(), second.ID)
	require.NoError(t, err)
	require.False(t, other.Bound)

	linked := h.svc.Handle(context.Background(), messageUpdate(99, "ru", "/start "+secondTicket.Code))
	require.Contains(t, linked[0].Text, "один счёт")
	require.Len(t, h.users.byID, 2)
	require.Empty(t, h.users.created)
	other, err = h.svc.BindStatus(context.Background(), second.ID)
	require.NoError(t, err)
	require.Equal(t, int64(99), other.TelegramUserID)
}

func TestBindRejectsWhenWebsiteUserIsAlreadyLinked(t *testing.T) {
	h := newHarness(t)
	website := h.addWebsiteUser(7, "person@example.com", 3)
	ticket, err := h.svc.IssueBindCode(context.Background(), website.ID)
	require.NoError(t, err)
	require.NoError(t, h.store.Insert(context.Background(), Account{
		UserID:         website.ID,
		TelegramUserID: 7,
		Language:       langRU,
	}))

	replies := h.svc.Handle(context.Background(), messageUpdate(8, "ru", "/bind "+ticket.Code))
	require.Contains(t, replies[0].Text, "другому Telegram")
	require.Empty(t, h.users.created)
	require.Len(t, h.users.byID, 1)
	status, err := h.svc.BindStatus(context.Background(), website.ID)
	require.NoError(t, err)
	require.Equal(t, int64(7), status.TelegramUserID)
}

func TestBindCodeIsSingleUse(t *testing.T) {
	h := newHarness(t)
	website := h.addWebsiteUser(7, "person@example.com", 1)
	ticket, err := h.svc.IssueBindCode(context.Background(), website.ID)
	require.NoError(t, err)
	h.svc.Handle(context.Background(), messageUpdate(42, "ru", "/start "+ticket.Code))
	replies := h.svc.Handle(context.Background(), messageUpdate(43, "ru", "/start "+ticket.Code))
	require.Contains(t, replies[0].Text, "истёк")
	require.Empty(t, h.users.created)
	require.Len(t, h.users.byID, 1)
	status, err := h.svc.BindStatus(context.Background(), website.ID)
	require.NoError(t, err)
	require.Equal(t, int64(42), status.TelegramUserID)
}

func TestExpiredOrMalformedBindCodeDoesNotCreateAccount(t *testing.T) {
	h := newHarness(t)
	website := h.addWebsiteUser(7, "person@example.com", 1)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	h.svc.binder = newMemoryBinder(h.users, h.store, h.assets, func() time.Time { return now })
	ticket, err := h.svc.IssueBindCode(context.Background(), website.ID)
	require.NoError(t, err)

	now = now.Add(bindCodeTTL + time.Minute)
	expired := h.svc.Handle(context.Background(), messageUpdate(42, "ru", "/start "+ticket.Code))
	require.Contains(t, expired[0].Text, "истёк")
	require.Empty(t, h.users.created)
	require.Len(t, h.users.byID, 1)

	malformed := h.svc.Handle(context.Background(), messageUpdate(42, "ru", "/start "+strings.Repeat("ab", 16)))
	require.Contains(t, malformed[0].Text, "истёк")
	require.Empty(t, h.users.created)

	prompt := h.svc.Handle(context.Background(), messageUpdate(42, "ru", "/bind"))
	require.Contains(t, prompt[0].Text, "/bind")
	require.Empty(t, h.users.created)
	require.Len(t, h.users.byID, 1)
}

func TestPlainStartStillCreatesTelegramAccount(t *testing.T) {
	h := newHarness(t)
	h.addWebsiteUser(7, "person@example.com", 1)
	replies := h.svc.Handle(context.Background(), messageUpdate(42, "ru", "/start"))
	require.Contains(t, replies[0].Text, "баланс")
	require.Equal(t, []string{"m:balance", "m:usage", "m:keys", "m:newkey", "m:topup", "m:lang"}, buttonData(replies[0]))
	require.Len(t, h.users.created, 1)
	require.Equal(t, service.SignupSourceTelegram, h.users.created[0].SignupSource)
	require.Len(t, h.users.byID, 2)
}

func TestNativeAbsorbStepsMoveBalanceOrdersKeysAndDeleteSource(t *testing.T) {
	steps := nativeAbsorbSteps()
	require.NotEmpty(t, steps)
	names := make([]string, 0, len(steps))
	joined := ""
	for _, step := range steps {
		names = append(names, step.Name)
		joined += step.Query + "\n"
	}
	require.Equal(t, "balance", names[0])
	require.Equal(t, "delete_source", names[len(names)-1])
	require.Less(t, indexOf(names, "telegram_account"), indexOf(names, "delete_source"))
	require.Contains(t, joined, "UPDATE api_keys")
	require.Contains(t, joined, "UPDATE payment_orders")
	require.Contains(t, joined, "UPDATE telegram_accounts")
	require.Contains(t, joined, "DELETE FROM users")
	require.Contains(t, joined, "signup_source = 'telegram'")
	require.NotContains(t, joined, "reply_keyboard")
}

func TestBindCodeEndpointRequiresAuthAndLinksWithoutSecondUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := newHarness(t)
	website := h.addWebsiteUser(7, "person@example.com", 6)
	runner := &Runner{cfg: Config{Enabled: true}, service: h.svc}
	engine := gin.New()
	runner.mountBind(engine, func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: website.ID})
		c.Next()
	})

	denied := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/user/telegram/bind-code", nil)
	engine.ServeHTTP(denied, req)
	require.Equal(t, http.StatusUnauthorized, denied.Code)
	require.Empty(t, h.users.created)

	ok := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/user/telegram/bind-code", nil)
	req.Header.Set("Authorization", "Bearer test")
	engine.ServeHTTP(ok, req)
	require.Equal(t, http.StatusOK, ok.Code)
	var body struct {
		Data struct {
			Code     string `json:"code"`
			DeepLink string `json:"deep_link"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(ok.Body.Bytes(), &body))
	require.Len(t, body.Data.Code, 32)
	require.True(t, strings.HasPrefix(body.Data.DeepLink, "https://t.me/sujinai_bot?start="))

	h.svc.Handle(context.Background(), messageUpdate(42, "ru", "/start "+body.Data.Code))
	require.Empty(t, h.users.created)
	require.Len(t, h.users.byID, 1)

	statusRec := httptest.NewRecorder()
	statusReq := httptest.NewRequest(http.MethodGet, "/api/v1/user/telegram/binding", nil)
	statusReq.Header.Set("Authorization", "Bearer test")
	engine.ServeHTTP(statusRec, statusReq)
	require.Equal(t, http.StatusOK, statusRec.Code)
	require.Contains(t, statusRec.Body.String(), `"bound":true`)
	require.Contains(t, statusRec.Body.String(), `"telegram_user_id":42`)
}

func (h *harness) addWebsiteUser(id int64, email string, balance float64) *service.User {
	user := &service.User{
		ID:           id,
		Email:        email,
		Username:     "person",
		Balance:      balance,
		Status:       service.StatusActive,
		SignupSource: "email",
		Role:         service.RoleUser,
	}
	h.users.byID[id] = user
	return user
}

func buttonData(reply Reply) []string {
	var data []string
	for _, row := range reply.Buttons {
		for _, button := range row {
			data = append(data, button.Data)
		}
	}
	return data
}

func indexOf(values []string, want string) int {
	for i, value := range values {
		if value == want {
			return i
		}
	}
	return -1
}
