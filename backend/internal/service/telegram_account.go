package service

import (
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// TelegramProfile is the admin-facing link between a backend user and Telegram.
// It is stored in telegram_accounts, not on the users row.
type TelegramProfile struct {
	UserID         int64
	TelegramUserID int64
	Username       string
}

// ErrWebsiteLoginDisabled is returned when a Telegram-native account is asked
// to sign in on the website or to set a website password.
var ErrWebsiteLoginDisabled = infraerrors.Forbidden(
	"WEBSITE_LOGIN_DISABLED",
	"this account cannot sign in on the website",
)

// DeniesWebsitePassword reports whether this account must not use a website password.
// Language preferences do not affect this check.
func DeniesWebsitePassword(user *User) bool {
	if user == nil {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(user.SignupSource), SignupSourceTelegram) {
		return true
	}
	return IsTelegramSyntheticEmail(user.Email)
}

// IsTelegramSyntheticEmail reports whether email is the reserved Telegram mailbox.
func IsTelegramSyntheticEmail(email string) bool {
	normalized := strings.ToLower(strings.TrimSpace(email))
	return strings.HasSuffix(normalized, TelegramSyntheticEmailDomain)
}
