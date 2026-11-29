package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
)

const (
	pendingNewKey = "newkey"
	pendingTopUp  = "topup"
)

// Identity is the Telegram user who sent an update.
type Identity struct {
	UserID       int64
	ChatID       int64
	ChatType     string
	Username     string
	FirstName    string
	LastName     string
	LanguageCode string
}

// Update is a private message or a button press.
type Update struct {
	Message  *IncomingMessage
	Callback *IncomingCallback
}

// IncomingMessage is a private text message.
type IncomingMessage struct {
	Identity
	Text string
}

// IncomingCallback is an inline button press.
type IncomingCallback struct {
	Identity
	ID   string
	Data string
}

// Button is one inline keyboard button.
type Button struct {
	Text string
	Data string
}

// Reply is one message to send back.
type Reply struct {
	ChatID     int64
	Text       string
	Buttons    [][]Button
	CallbackID string
}

type userDirectory interface {
	Create(ctx context.Context, user *service.User) error
	GetByID(ctx context.Context, id int64) (*service.User, error)
	GetByEmail(ctx context.Context, email string) (*service.User, error)
}

type keyDirectory interface {
	Create(ctx context.Context, userID int64, req service.CreateAPIKeyRequest) (*service.APIKey, error)
	List(ctx context.Context, userID int64, params pagination.PaginationParams, filters service.APIKeyListFilters) ([]service.APIKey, *pagination.PaginationResult, error)
}

type usageDirectory interface {
	GetUserDashboardStats(ctx context.Context, userID int64) (*usagestats.UserDashboardStats, error)
}

type topUpDirectory interface {
	CreateTelegramCryptoInvoice(ctx context.Context, in service.TelegramCryptoInvoice) (*service.TelegramCryptoInvoiceResult, error)
	ConfirmTelegramCryptoInvoice(ctx context.Context, orderID int64, transactionRef string) error
}

type signupDefaults interface {
	Concurrency(ctx context.Context) int
	RPMLimit(ctx context.Context) int
}

type fixedDefaults struct {
	concurrency int
	rpm         int
}

func (d fixedDefaults) Concurrency(context.Context) int {
	if d.concurrency <= 0 {
		return 5
	}
	return d.concurrency
}

func (d fixedDefaults) RPMLimit(context.Context) int { return d.rpm }

type settingDefaults struct {
	settings *service.SettingService
}

func (d settingDefaults) Concurrency(ctx context.Context) int {
	if d.settings == nil {
		return 5
	}
	value := d.settings.GetDefaultConcurrency(ctx)
	if value <= 0 {
		return 5
	}
	return value
}

func (d settingDefaults) RPMLimit(ctx context.Context) int {
	if d.settings == nil {
		return 0
	}
	value := d.settings.GetDefaultUserRPMLimit(ctx)
	if value < 0 {
		return 0
	}
	return value
}

// Service implements the bot flows on top of the existing backend.
type Service struct {
	users       userDirectory
	keys        keyDirectory
	usage       usageDirectory
	topups      topUpDirectory
	store       AccountStore
	groups      GroupDirectory
	group       GroupConfig
	assets      []CryptoAsset
	orderTTL    time.Duration
	defaults    signupDefaults
	binder      Binder
	botUsername string
}

func newService(
	users userDirectory,
	keys keyDirectory,
	usage usageDirectory,
	topups topUpDirectory,
	store AccountStore,
	groups GroupDirectory,
	cfg Config,
	defaults signupDefaults,
) *Service {
	if defaults == nil {
		defaults = fixedDefaults{concurrency: 5}
	}
	ttl := cfg.OrderTTL
	if ttl <= 0 {
		ttl = defaultOrderTTL
	}
	username := strings.TrimSpace(cfg.BotUsername)
	if username == "" {
		username = defaultBotUsername
	}
	return &Service{
		users:       users,
		keys:        keys,
		usage:       usage,
		topups:      topups,
		store:       store,
		groups:      groups,
		group:       cfg.Group,
		assets:      cfg.Assets,
		orderTTL:    ttl,
		defaults:    defaults,
		botUsername: username,
	}
}

// ConfirmOrder credits a confirmed crypto top-up. It does not create an API key.
func (s *Service) ConfirmOrder(ctx context.Context, orderID int64, transactionRef string) error {
	if s == nil || s.topups == nil {
		return errors.New("top-up is unavailable")
	}
	return s.topups.ConfirmTelegramCryptoInvoice(ctx, orderID, transactionRef)
}

// Handle turns one Telegram update into replies.
func (s *Service) Handle(ctx context.Context, update Update) []Reply {
	identity, textValue, callbackID, data, ok := unpack(update)
	if !ok {
		return nil
	}
	if callbackID == "" {
		command, arg := parseCommand(textValue)
		if code, attempt, bare := bindAttempt(command, arg); attempt {
			return s.handleBind(ctx, identity, code, bare)
		}
	}
	account, user, err := s.ensure(ctx, identity)
	if err != nil {
		if errors.Is(err, errGroupUnusable) || errors.Is(err, errGroupNotFound) || errors.Is(err, errGroupAmbiguous) || errors.Is(err, errGroupNameMismatch) {
			return []Reply{{ChatID: identity.ChatID, Text: text(langRU, "group_unavailable"), CallbackID: callbackID}}
		}
		return []Reply{{ChatID: identity.ChatID, Text: text(langRU, "error"), CallbackID: callbackID}}
	}
	lang := account.Language
	if callbackID != "" {
		return s.handleData(ctx, identity, account, user, lang, data, callbackID)
	}
	command, arg := parseCommand(textValue)
	if command != "" {
		return s.handleCommand(ctx, identity, account, user, lang, command, arg)
	}
	return s.handlePending(ctx, identity, account, user, lang, textValue)
}

func unpack(update Update) (Identity, string, string, string, bool) {
	if update.Callback != nil {
		if update.Callback.UserID <= 0 || !privateChat(update.Callback.ChatType) {
			return Identity{}, "", "", "", false
		}
		return update.Callback.Identity, "", update.Callback.ID, strings.TrimSpace(update.Callback.Data), true
	}
	if update.Message == nil || update.Message.UserID <= 0 || !privateChat(update.Message.ChatType) {
		return Identity{}, "", "", "", false
	}
	return update.Message.Identity, strings.TrimSpace(update.Message.Text), "", "", true
}

func privateChat(chatType string) bool {
	return chatType == "" || chatType == "private"
}

func (s *Service) ensure(ctx context.Context, identity Identity) (*Account, *service.User, error) {
	existing, err := s.store.FindByTelegramUserID(ctx, identity.UserID)
	if err == nil && existing != nil {
		username, displayName := profileNames(identity)
		if username != existing.Username || displayName != existing.DisplayName {
			if updateErr := s.store.UpdateProfile(ctx, identity.UserID, username, displayName); updateErr == nil {
				existing.Username = username
				existing.DisplayName = displayName
			}
		}
		user, getErr := s.users.GetByID(ctx, existing.UserID)
		if getErr != nil {
			return nil, nil, getErr
		}
		return existing, user, nil
	}
	if err != nil && !errors.Is(err, errAccountNotFound) {
		return nil, nil, err
	}

	group, err := ResolveGroup(ctx, s.groups, s.group)
	if err != nil {
		return nil, nil, err
	}
	email := telegramEmail(identity.UserID)
	username, displayName := profileNames(identity)
	user := &service.User{
		Email:                email,
		Username:             truncateRunes(firstNonEmpty(username, displayName), 100),
		PasswordHash:         service.WebsitePasswordDisabledHash,
		Role:                 service.RoleUser,
		Balance:              0,
		Concurrency:          s.defaults.Concurrency(ctx),
		RPMLimit:             s.defaults.RPMLimit(ctx),
		Status:               service.StatusActive,
		SignupSource:         service.SignupSourceTelegram,
		RestrictPublicGroups: true,
		AllowedGroups:        []int64{group.ID},
	}
	if err := s.users.Create(ctx, user); err != nil {
		if !errors.Is(err, service.ErrEmailExists) {
			return nil, nil, err
		}
		user, err = s.users.GetByEmail(ctx, email)
		if err != nil {
			return nil, nil, err
		}
	}
	if !service.IsTelegramSyntheticEmail(user.Email) || user.ID <= 0 {
		return nil, nil, errors.New("telegram user was not created")
	}
	account := Account{
		UserID:         user.ID,
		TelegramUserID: identity.UserID,
		Username:       username,
		DisplayName:    displayName,
		Language:       normalizeLanguage(identity.LanguageCode),
	}
	if err := s.store.Insert(ctx, account); err != nil {
		if !errors.Is(err, errAccountExists) {
			return nil, nil, err
		}
		reloaded, reloadErr := s.store.FindByTelegramUserID(ctx, identity.UserID)
		if reloadErr != nil {
			return nil, nil, reloadErr
		}
		loaded, getErr := s.users.GetByID(ctx, reloaded.UserID)
		if getErr != nil {
			return nil, nil, getErr
		}
		return reloaded, loaded, nil
	}
	return &account, user, nil
}

func telegramEmail(telegramUserID int64) string {
	return fmt.Sprintf("tg-%d%s", telegramUserID, service.TelegramSyntheticEmailDomain)
}

func profileNames(identity Identity) (string, string) {
	username := strings.TrimPrefix(strings.TrimSpace(identity.Username), "@")
	display := strings.TrimSpace(strings.TrimSpace(identity.FirstName) + " " + strings.TrimSpace(identity.LastName))
	return truncateRunes(username, 100), truncateRunes(display, 100)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func truncateRunes(value string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit])
}

// IssueBindCode creates a one-time code for a signed-in website user.
func (s *Service) IssueBindCode(ctx context.Context, userID int64) (BindTicket, error) {
	if s == nil || s.binder == nil {
		return BindTicket{}, errBindUnavailable
	}
	ticket, err := s.binder.Issue(ctx, userID)
	if err != nil {
		return BindTicket{}, err
	}
	ticket.BotUsername = s.botUsername
	ticket.DeepLink = bindDeepLink(s.botUsername, ticket.Code)
	return ticket, nil
}

// BindStatus reports the Telegram link for a website user.
func (s *Service) BindStatus(ctx context.Context, userID int64) (BindStatus, error) {
	if s == nil || s.binder == nil {
		return BindStatus{}, errBindUnavailable
	}
	return s.binder.Status(ctx, userID)
}

func (s *Service) handleBind(ctx context.Context, identity Identity, code string, bare bool) []Reply {
	lang := s.bindLanguage(ctx, identity)
	if s != nil && s.store != nil {
		_ = s.store.UpdatePending(ctx, identity.UserID, "", "")
	}
	if bare {
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "bind_prompt")}}
	}
	account, _, already, err := s.completeBind(ctx, identity, code)
	if err != nil {
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, bindErrorKey(err))}}
	}
	if account.Language != "" {
		lang = account.Language
	}
	key := "bind_ok"
	if already {
		key = "bind_already"
	}
	return []Reply{s.menuReply(identity.ChatID, lang, text(lang, key), "")}
}

func (s *Service) completeBind(ctx context.Context, identity Identity, code string) (Account, *service.User, bool, error) {
	if s == nil || s.binder == nil {
		return Account{}, nil, false, errBindUnavailable
	}
	groupID := int64(0)
	group, err := ResolveGroup(ctx, s.groups, s.group)
	if err != nil {
		slog.Error("telegram bind group grant skipped", "error", err)
	} else {
		groupID = group.ID
	}
	return s.binder.Complete(ctx, identity, code, groupID)
}

func (s *Service) bindLanguage(ctx context.Context, identity Identity) string {
	if s != nil && s.store != nil {
		account, err := s.store.FindByTelegramUserID(ctx, identity.UserID)
		if err == nil && account != nil && account.Language != "" {
			return account.Language
		}
	}
	return normalizeLanguage(identity.LanguageCode)
}

func bindErrorKey(err error) string {
	switch {
	case errors.Is(err, errBindInvalid), errors.Is(err, errBindInactive):
		return "bind_invalid"
	case errors.Is(err, errBindConflict), errors.Is(err, errAccountExists):
		return "bind_conflict"
	case errors.Is(err, errBindTaken):
		return "bind_taken"
	case errors.Is(err, errBindNotWebsite):
		return "bind_not_website"
	case errors.Is(err, errBindUnavailable):
		return "bind_unavailable"
	default:
		return "error"
	}
}

func parseCommand(raw string) (string, string) {
	if !strings.HasPrefix(raw, "/") {
		return "", ""
	}
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return "", ""
	}
	name := strings.ToLower(fields[0])
	if at := strings.IndexByte(name, '@'); at >= 0 {
		name = name[:at]
	}
	return name, strings.TrimSpace(strings.TrimPrefix(raw, fields[0]))
}

func (s *Service) handleCommand(ctx context.Context, identity Identity, account *Account, user *service.User, lang, command, arg string) []Reply {
	_ = s.store.UpdatePending(ctx, identity.UserID, "", "")
	account.PendingAction = ""
	account.PendingAssetID = ""
	switch command {
	case "/start":
		return []Reply{s.menuReply(identity.ChatID, lang, text(lang, "welcome"), "")}
	case "/help":
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "help")}}
	case "/menu":
		return []Reply{s.menuReply(identity.ChatID, lang, text(lang, "menu"), "")}
	case "/balance":
		return []Reply{s.balanceReply(identity.ChatID, lang, user)}
	case "/usage":
		return s.usageReplies(ctx, identity.ChatID, lang, user)
	case "/keys":
		return s.keyReplies(ctx, identity.ChatID, lang, user)
	case "/newkey":
		if arg != "" {
			return s.createKeyReplies(ctx, identity, account, user, lang, arg)
		}
		return s.askKeyName(ctx, identity, account, lang)
	case "/topup":
		return s.topUpMenu(ctx, identity, account, lang)
	case "/language":
		return []Reply{s.languageReply(identity.ChatID, lang, "")}
	case "/cancel":
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "cancelled")}}
	default:
		return []Reply{s.menuReply(identity.ChatID, lang, text(lang, "help"), "")}
	}
}

func (s *Service) handleData(ctx context.Context, identity Identity, account *Account, user *service.User, lang, data, callbackID string) []Reply {
	switch {
	case data == "m:balance":
		reply := s.balanceReply(identity.ChatID, lang, user)
		reply.CallbackID = callbackID
		return []Reply{reply}
	case data == "m:usage":
		replies := s.usageReplies(ctx, identity.ChatID, lang, user)
		return withCallback(replies, callbackID)
	case data == "m:keys":
		return withCallback(s.keyReplies(ctx, identity.ChatID, lang, user), callbackID)
	case data == "m:newkey":
		return withCallback(s.askKeyName(ctx, identity, account, lang), callbackID)
	case data == "m:topup":
		return withCallback(s.topUpMenu(ctx, identity, account, lang), callbackID)
	case data == "m:lang":
		reply := s.languageReply(identity.ChatID, lang, callbackID)
		return []Reply{reply}
	case data == "x":
		_ = s.store.UpdatePending(ctx, identity.UserID, "", "")
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "cancelled"), CallbackID: callbackID}}
	case strings.HasPrefix(data, "l:"):
		return s.setLanguage(ctx, identity, account, strings.TrimPrefix(data, "l:"), callbackID)
	case strings.HasPrefix(data, "a:"):
		return s.askTopUpAmount(ctx, identity, account, lang, strings.TrimPrefix(data, "a:"), callbackID)
	default:
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "menu"), CallbackID: callbackID}}
	}
}

func withCallback(replies []Reply, callbackID string) []Reply {
	if len(replies) == 0 {
		return []Reply{{CallbackID: callbackID}}
	}
	replies[0].CallbackID = callbackID
	return replies
}

func (s *Service) handlePending(ctx context.Context, identity Identity, account *Account, user *service.User, lang, raw string) []Reply {
	switch account.PendingAction {
	case pendingNewKey:
		return s.createKeyReplies(ctx, identity, account, user, lang, raw)
	case pendingTopUp:
		return s.createTopUpReplies(ctx, identity, account, user, lang, raw)
	default:
		return []Reply{s.menuReply(identity.ChatID, lang, text(lang, "menu"), "")}
	}
}

func (s *Service) balanceReply(chatID int64, lang string, user *service.User) Reply {
	return Reply{ChatID: chatID, Text: text(lang, "balance", formatMoney(user.Balance))}
}

func (s *Service) usageReplies(ctx context.Context, chatID int64, lang string, user *service.User) []Reply {
	if s.usage == nil {
		return []Reply{{ChatID: chatID, Text: text(lang, "error")}}
	}
	stats, err := s.usage.GetUserDashboardStats(ctx, user.ID)
	if err != nil || stats == nil {
		return []Reply{{ChatID: chatID, Text: text(lang, "error")}}
	}
	return []Reply{{ChatID: chatID, Text: text(lang, "usage", stats.TotalRequests, stats.TotalTokens, formatMoney(stats.TotalActualCost), formatMoney(stats.TodayActualCost))}}
}

func (s *Service) keyReplies(ctx context.Context, chatID int64, lang string, user *service.User) []Reply {
	if s.keys == nil {
		return []Reply{{ChatID: chatID, Text: text(lang, "error")}}
	}
	keys, _, err := s.keys.List(ctx, user.ID, pagination.PaginationParams{Page: 1, PageSize: 10}, service.APIKeyListFilters{})
	if err != nil {
		return []Reply{{ChatID: chatID, Text: text(lang, "error")}}
	}
	if len(keys) == 0 {
		return []Reply{{ChatID: chatID, Text: text(lang, "keys_empty")}}
	}
	lines := []string{text(lang, "keys_header")}
	for i := range keys {
		lines = append(lines, text(lang, "key_line", keys[i].Name, statusLabel(lang, keys[i].Status), maskKey(keys[i].Key)))
	}
	return []Reply{{ChatID: chatID, Text: strings.Join(lines, "\n")}}
}

func (s *Service) askKeyName(ctx context.Context, identity Identity, account *Account, lang string) []Reply {
	if err := s.store.UpdatePending(ctx, identity.UserID, pendingNewKey, ""); err != nil {
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "error")}}
	}
	account.PendingAction = pendingNewKey
	return []Reply{{
		ChatID: identity.ChatID,
		Text:   text(lang, "key_prompt"),
		Buttons: [][]Button{{
			{Text: text(lang, "btn_cancel"), Data: "x"},
		}},
	}}
}

func (s *Service) createKeyReplies(ctx context.Context, identity Identity, account *Account, user *service.User, lang, name string) []Reply {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 64 || strings.ContainsAny(name, "\r\n\t") {
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "key_bad_name")}}
	}
	group, err := ResolveGroup(ctx, s.groups, s.group)
	if err != nil {
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "group_unavailable")}}
	}
	created, err := s.keys.Create(ctx, user.ID, service.CreateAPIKeyRequest{
		Name:    name,
		GroupID: &group.ID,
	})
	_ = s.store.UpdatePending(ctx, identity.UserID, "", "")
	account.PendingAction = ""
	if err != nil || created == nil {
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "error")}}
	}
	return []Reply{{ChatID: identity.ChatID, Text: text(lang, "key_created", created.Key)}}
}

func (s *Service) topUpMenu(ctx context.Context, identity Identity, account *Account, lang string) []Reply {
	_ = s.store.UpdatePending(ctx, identity.UserID, "", "")
	account.PendingAction = ""
	if len(s.assets) == 0 || s.topups == nil {
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "topup_unavailable")}}
	}
	rows := make([][]Button, 0, len(s.assets))
	for _, asset := range s.assets {
		rows = append(rows, []Button{{
			Text: truncateRunes(asset.Label+" · "+asset.Network, 40),
			Data: "a:" + asset.ID,
		}})
	}
	return []Reply{{ChatID: identity.ChatID, Text: text(lang, "topup_pick"), Buttons: rows}}
}

func (s *Service) askTopUpAmount(ctx context.Context, identity Identity, account *Account, lang, assetID, callbackID string) []Reply {
	asset, ok := s.assetByID(assetID)
	if !ok {
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "topup_unavailable"), CallbackID: callbackID}}
	}
	if err := s.store.UpdatePending(ctx, identity.UserID, pendingTopUp, asset.ID); err != nil {
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "error"), CallbackID: callbackID}}
	}
	account.PendingAction = pendingTopUp
	account.PendingAssetID = asset.ID
	return []Reply{{
		ChatID:     identity.ChatID,
		Text:       text(lang, "topup_amount"),
		CallbackID: callbackID,
		Buttons:    [][]Button{{{Text: text(lang, "btn_cancel"), Data: "x"}}},
	}}
}

func (s *Service) createTopUpReplies(ctx context.Context, identity Identity, account *Account, user *service.User, lang, raw string) []Reply {
	asset, ok := s.assetByID(account.PendingAssetID)
	if !ok || s.topups == nil {
		_ = s.store.UpdatePending(ctx, identity.UserID, "", "")
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "topup_unavailable")}}
	}
	credit, err := ParseBalanceCredit(raw)
	if err != nil {
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "amount_invalid")}}
	}
	cryptoAmount, err := QuoteCrypto(credit, asset.BalancePerUnit, asset.Decimals)
	if err != nil {
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "topup_too_small")}}
	}
	amount, _ := credit.Float64()
	invoice, err := s.topups.CreateTelegramCryptoInvoice(ctx, service.TelegramCryptoInvoice{
		UserID:        user.ID,
		UserEmail:     user.Email,
		UserName:      truncateRunes(user.Username, 100),
		BalanceCredit: amount,
		CryptoAmount:  cryptoAmount,
		AssetID:       asset.ID,
		AssetLabel:    asset.Label,
		Network:       asset.Network,
		Address:       asset.Address,
		ExpiresAt:     time.Now().Add(s.orderTTL),
	})
	_ = s.store.UpdatePending(ctx, identity.UserID, "", "")
	account.PendingAction = ""
	if err != nil || invoice == nil {
		return []Reply{{ChatID: identity.ChatID, Text: text(lang, "error")}}
	}
	return []Reply{{
		ChatID: identity.ChatID,
		Text: text(lang, "topup_invoice",
			invoice.CryptoAmount,
			invoice.AssetLabel,
			invoice.Network,
			invoice.Address,
			invoice.OutTradeNo,
		),
	}}
}

func (s *Service) setLanguage(ctx context.Context, identity Identity, account *Account, raw, callbackID string) []Reply {
	switch raw {
	case langRU, langEN, langZHHant:
	default:
		raw = langRU
	}
	lang := raw
	if err := s.store.UpdateLanguage(ctx, identity.UserID, lang); err != nil {
		return []Reply{{ChatID: identity.ChatID, Text: text(account.Language, "error"), CallbackID: callbackID}}
	}
	account.Language = lang
	return []Reply{s.menuReply(identity.ChatID, lang, text(lang, "language_saved"), callbackID)}
}

func (s *Service) assetByID(id string) (CryptoAsset, bool) {
	for _, asset := range s.assets {
		if asset.ID == id {
			return asset, true
		}
	}
	return CryptoAsset{}, false
}

func (s *Service) menuReply(chatID int64, lang, body, callbackID string) Reply {
	return Reply{
		ChatID:     chatID,
		Text:       body,
		CallbackID: callbackID,
		Buttons: [][]Button{
			{{Text: text(lang, "btn_balance"), Data: "m:balance"}, {Text: text(lang, "btn_usage"), Data: "m:usage"}},
			{{Text: text(lang, "btn_keys"), Data: "m:keys"}, {Text: text(lang, "btn_newkey"), Data: "m:newkey"}},
			{{Text: text(lang, "btn_topup"), Data: "m:topup"}, {Text: text(lang, "btn_language"), Data: "m:lang"}},
		},
	}
}

func (s *Service) languageReply(chatID int64, lang, callbackID string) Reply {
	return Reply{
		ChatID:     chatID,
		Text:       text(lang, "language"),
		CallbackID: callbackID,
		Buttons: [][]Button{{
			{Text: text(lang, "btn_ru"), Data: "l:ru"},
			{Text: text(lang, "btn_en"), Data: "l:en"},
			{Text: text(lang, "btn_zh_hant"), Data: "l:zh-Hant"},
		}},
	}
}

func statusLabel(lang, status string) string {
	switch status {
	case service.StatusActive:
		return text(lang, "status_active")
	case service.StatusDisabled:
		return text(lang, "status_disabled")
	default:
		return status
	}
}

func maskKey(key string) string {
	if len(key) <= 12 {
		return key
	}
	return key[:8] + "…"
}

func formatMoney(amount float64) string {
	return decimal.NewFromFloat(amount).Round(2).StringFixed(2)
}
