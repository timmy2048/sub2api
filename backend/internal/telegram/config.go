package telegram

import (
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const (
	envBotToken       = "TELEGRAM_BOT_TOKEN"
	envWebhookURL     = "TELEGRAM_WEBHOOK_URL"
	envWebhookSecret  = "TELEGRAM_WEBHOOK_SECRET"
	envGroupID        = "TELEGRAM_GROUP_ID"
	envGroupName      = "TELEGRAM_GROUP_NAME"
	envConfirmSecret  = "TELEGRAM_CRYPTO_CONFIRM_SECRET"
	envOrderTTLMinute = "TELEGRAM_CRYPTO_ORDER_TTL_MINUTES"

	// DefaultGroupName is the production name of the Russian exclusive group.
	DefaultGroupName = "俄罗斯组"
	// DefaultGroupID is the production id of 俄罗斯组. It is used only when
	// that row still has this name and the operator did not set an override.
	DefaultGroupID int64 = 5

	// defaultOrderTTL is kept so an existing TELEGRAM_CRYPTO_ORDER_TTL_MINUTES
	// value still parses. USDT invoices use the website pay window instead.
	defaultOrderTTL = 60 * time.Minute
)

// CryptoAsset is one USDT network the bot can invoice. The receive address
// comes from the website USDT config at runtime. Chain is ethereum, bsc, or polygon.
type CryptoAsset struct {
	ID             string
	Label          string
	Network        string
	Chain          string
	Address        string
	BalancePerUnit decimal.Decimal
	Decimals       int32
}

// Config is the bot runtime configuration. Secrets stay in the environment.
type Config struct {
	Enabled       bool
	Token         string
	WebhookURL    string
	WebhookSecret string
	Group         GroupConfig
	ConfirmSecret string
	OrderTTL      time.Duration
}

// GroupConfig selects the exclusive group for new bot accounts.
type GroupConfig struct {
	ID      int64
	IDSet   bool
	Name    string
	NameSet bool
}

// LoadFromEnv reads bot settings. An empty token disables the bot.
// Invalid settings return an error that does not include secret values.
// Top-up does not depend on TELEGRAM_CRYPTO_ASSETS, and
// TELEGRAM_CRYPTO_CONFIRM_SECRET is not required for the process to start.
func LoadFromEnv() (Config, error) {
	token := strings.TrimSpace(os.Getenv(envBotToken))
	if token == "" {
		return Config{}, nil
	}
	if strings.ContainsAny(token, " \t\r\n") {
		return Config{}, errors.New(envBotToken + " is invalid")
	}
	cfg := Config{Enabled: true, Token: token, OrderTTL: defaultOrderTTL}

	group, err := loadGroupConfig()
	if err != nil {
		return Config{}, err
	}
	cfg.Group = group

	webhookURL := strings.TrimSpace(os.Getenv(envWebhookURL))
	webhookSecret := strings.TrimSpace(os.Getenv(envWebhookSecret))
	if webhookURL != "" {
		if err := validateWebhookURL(webhookURL); err != nil {
			return Config{}, err
		}
		if webhookSecret == "" {
			return Config{}, errors.New(envWebhookSecret + " is required when " + envWebhookURL + " is set")
		}
		cfg.WebhookURL = webhookURL
		cfg.WebhookSecret = webhookSecret
	}

	cfg.ConfirmSecret = strings.TrimSpace(os.Getenv(envConfirmSecret))

	// USDT invoices expire after the website pay window (30 minutes). This
	// setting is still validated so a bad value fails startup, and it does not
	// lengthen or shorten that USDT deadline.
	if raw := strings.TrimSpace(os.Getenv(envOrderTTLMinute)); raw != "" {
		minutes, convErr := strconv.Atoi(raw)
		if convErr != nil || minutes < 5 || minutes > 24*60 {
			return Config{}, errors.New(envOrderTTLMinute + " must be a whole number of minutes from 5 to 1440")
		}
		cfg.OrderTTL = time.Duration(minutes) * time.Minute
	}
	return cfg, nil
}

func loadGroupConfig() (GroupConfig, error) {
	cfg := GroupConfig{Name: DefaultGroupName}
	if raw, ok := os.LookupEnv(envGroupName); ok && strings.TrimSpace(raw) != "" {
		cfg.Name = strings.TrimSpace(raw)
		cfg.NameSet = true
	}
	rawID, idSet := os.LookupEnv(envGroupID)
	if !idSet || strings.TrimSpace(rawID) == "" {
		return cfg, nil
	}
	id, err := strconv.ParseInt(strings.TrimSpace(rawID), 10, 64)
	if err != nil || id <= 0 {
		return GroupConfig{}, errors.New(envGroupID + " must be a positive integer")
	}
	cfg.ID = id
	cfg.IDSet = true
	return cfg, nil
}

func validateWebhookURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return errors.New(envWebhookURL + " must be an https URL")
	}
	return nil
}
