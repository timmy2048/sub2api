package telegram

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const bindCodeTTL = 10 * time.Minute

var (
	errBindInvalid      = errors.New("bind code is invalid")
	errBindConflict     = errors.New("telegram account is linked to another website user")
	errBindTaken        = errors.New("website account is already linked")
	errBindNotWebsite   = errors.New("only a website account can be linked")
	errBindInactive     = errors.New("account is not active")
	errBindUnavailable  = errors.New("bind is unavailable")
	errBindUserNotFound = errors.New("user not found")
)

// BindTicket is a one-time code for the signed-in website user.
// Code is returned once. Only its hash is stored.
type BindTicket struct {
	Code        string
	ExpiresAt   time.Time
	DeepLink    string
	BotUsername string
}

// BindStatus reports whether a website user already has a Telegram link.
type BindStatus struct {
	Bound            bool
	TelegramUserID   int64
	TelegramUsername string
}

// Binder issues and redeems account-link codes.
type Binder interface {
	Issue(ctx context.Context, userID int64) (BindTicket, error)
	Complete(ctx context.Context, identity Identity, code string, groupID int64) (Account, *service.User, bool, error)
	Status(ctx context.Context, userID int64) (BindStatus, error)
}

type bindDeps interface {
	GetUser(ctx context.Context, id int64) (*service.User, error)
	FindTelegram(ctx context.Context, telegramUserID int64) (*Account, error)
	FindByWebsiteUser(ctx context.Context, userID int64) (*Account, error)
	InsertTelegram(ctx context.Context, account Account) error
	UpdateTelegramProfile(ctx context.Context, telegramUserID int64, username, displayName string) error
	GrantGroup(ctx context.Context, userID, groupID int64) error
	AbsorbNative(ctx context.Context, sourceID, targetID, telegramUserID, groupID int64, username, displayName string) error
	LookupCode(ctx context.Context, codeHash string, now time.Time) (int64, error)
	ConsumeCode(ctx context.Context, codeHash string, now time.Time) error
	SaveCode(ctx context.Context, userID int64, codeHash string, expires time.Time) error
	BoundStatus(ctx context.Context, userID int64) (BindStatus, error)
}

func isTelegramNative(user *service.User) bool {
	return service.DeniesWebsitePassword(user)
}

func newBindCode() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func bindCodeHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func isBindCode(code string) bool {
	if len(code) != 32 {
		return false
	}
	for _, r := range code {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func bindDeepLink(username, code string) string {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	if username == "" {
		username = defaultBotUsername
	}
	return "https://t.me/" + username + "?start=" + code
}

// bindAttempt reports whether this private command is an account-link attempt.
// A /start payload is a bind attempt only when it is a link code, so other
// deep-link payloads keep the existing first-message behavior.
func bindAttempt(command, arg string) (code string, attempt bool, bare bool) {
	fields := strings.Fields(arg)
	token := ""
	if len(fields) > 0 {
		token = strings.ToLower(fields[0])
	}
	switch command {
	case "/bind":
		if token == "" {
			return "", true, true
		}
		return token, true, false
	case "/start":
		if isBindCode(token) {
			return token, true, false
		}
		return "", false, false
	default:
		return "", false, false
	}
}

func issueBind(ctx context.Context, deps bindDeps, userID int64, now time.Time) (BindTicket, error) {
	if userID <= 0 {
		return BindTicket{}, errBindUserNotFound
	}
	user, err := deps.GetUser(ctx, userID)
	if err != nil {
		if errors.Is(err, errBindUserNotFound) {
			return BindTicket{}, errBindUserNotFound
		}
		return BindTicket{}, err
	}
	if user == nil {
		return BindTicket{}, errBindUserNotFound
	}
	if !user.IsActive() {
		return BindTicket{}, errBindInactive
	}
	if isTelegramNative(user) {
		return BindTicket{}, errBindNotWebsite
	}
	status, err := deps.BoundStatus(ctx, userID)
	if err != nil {
		return BindTicket{}, err
	}
	if status.Bound {
		return BindTicket{}, errBindTaken
	}
	code, err := newBindCode()
	if err != nil {
		return BindTicket{}, err
	}
	expires := now.UTC().Add(bindCodeTTL)
	if err := deps.SaveCode(ctx, userID, bindCodeHash(code), expires); err != nil {
		return BindTicket{}, err
	}
	return BindTicket{Code: code, ExpiresAt: expires}, nil
}

// applyBind links a Telegram user to the website user named by the code.
// It does not create a users row. A telegram-native users row is absorbed
// and removed so one users row remains.
func applyBind(ctx context.Context, deps bindDeps, identity Identity, code string, groupID int64, now time.Time) (Account, *service.User, bool, error) {
	code = strings.ToLower(strings.TrimSpace(code))
	if !isBindCode(code) {
		return Account{}, nil, false, errBindInvalid
	}
	now = now.UTC()
	hash := bindCodeHash(code)
	userID, err := deps.LookupCode(ctx, hash, now)
	if err != nil {
		if errors.Is(err, errBindInvalid) {
			return Account{}, nil, false, errBindInvalid
		}
		return Account{}, nil, false, err
	}
	target, err := deps.GetUser(ctx, userID)
	if err != nil {
		if errors.Is(err, errBindUserNotFound) {
			return Account{}, nil, false, errBindInvalid
		}
		return Account{}, nil, false, err
	}
	if target == nil {
		return Account{}, nil, false, errBindInvalid
	}
	if !target.IsActive() {
		return Account{}, nil, false, errBindInactive
	}
	if isTelegramNative(target) {
		return Account{}, nil, false, errBindNotWebsite
	}
	linked, err := deps.FindByWebsiteUser(ctx, target.ID)
	if err != nil && !errors.Is(err, errAccountNotFound) {
		return Account{}, nil, false, err
	}
	if linked != nil && linked.TelegramUserID != identity.UserID {
		return Account{}, nil, false, errBindTaken
	}
	username, displayName := profileNames(identity)
	current, findErr := deps.FindTelegram(ctx, identity.UserID)
	if findErr != nil && !errors.Is(findErr, errAccountNotFound) {
		return Account{}, nil, false, findErr
	}
	already := false
	switch {
	case current == nil && linked != nil && linked.TelegramUserID == identity.UserID:
		already = true
		current = linked
		if err := deps.UpdateTelegramProfile(ctx, identity.UserID, username, displayName); err != nil {
			return Account{}, nil, false, err
		}
		current.Username = username
		current.DisplayName = displayName
	case current == nil:
		account := Account{
			UserID:         target.ID,
			TelegramUserID: identity.UserID,
			Username:       username,
			DisplayName:    displayName,
			Language:       normalizeLanguage(identity.LanguageCode),
		}
		if err := deps.InsertTelegram(ctx, account); err != nil {
			return Account{}, nil, false, err
		}
		if groupID > 0 {
			if err := deps.GrantGroup(ctx, target.ID, groupID); err != nil {
				return Account{}, nil, false, err
			}
		}
		current = &account
	case current.UserID == target.ID:
		already = true
		if err := deps.UpdateTelegramProfile(ctx, identity.UserID, username, displayName); err != nil {
			return Account{}, nil, false, err
		}
		current.Username = username
		current.DisplayName = displayName
	default:
		source, sourceErr := deps.GetUser(ctx, current.UserID)
		if sourceErr != nil && !errors.Is(sourceErr, errBindUserNotFound) {
			return Account{}, nil, false, sourceErr
		}
		if sourceErr != nil || source == nil || !isTelegramNative(source) || source.ID == target.ID {
			return Account{}, nil, false, errBindConflict
		}
		if err := deps.AbsorbNative(ctx, source.ID, target.ID, identity.UserID, groupID, username, displayName); err != nil {
			return Account{}, nil, false, err
		}
		reloaded, reloadErr := deps.GetUser(ctx, target.ID)
		if reloadErr != nil || reloaded == nil {
			return Account{}, nil, false, errBindInvalid
		}
		target = reloaded
		reloadedAccount, accountErr := deps.FindTelegram(ctx, identity.UserID)
		if accountErr != nil || reloadedAccount == nil {
			return Account{}, nil, false, errBindInvalid
		}
		current = reloadedAccount
	}
	if err := deps.ConsumeCode(ctx, hash, now); err != nil {
		return Account{}, nil, false, err
	}
	return *current, target, already, nil
}
