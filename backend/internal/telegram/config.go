package telegram

import (
	"encoding/json"
	"errors"
	"fmt"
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
	envCryptoAssets   = "TELEGRAM_CRYPTO_ASSETS"
	envConfirmSecret  = "TELEGRAM_CRYPTO_CONFIRM_SECRET"
	envOrderTTLMinute = "TELEGRAM_CRYPTO_ORDER_TTL_MINUTES"
	envBotUsername    = "TELEGRAM_BOT_USERNAME"

	// defaultBotUsername is @sujinai_bot without the @. It is not a secret.
	defaultBotUsername = "sujinai_bot"

	// DefaultGroupName is the production name of the Russian exclusive group.
	DefaultGroupName = "俄罗斯组"
	// DefaultGroupID is the production id of 俄罗斯组. It is used only when
	// that row still has this name and the operator did not set an override.
	DefaultGroupID int64 = 5

	defaultOrderTTL = 60 * time.Minute
	maxAssets       = 20
)

// CryptoAsset is one operator-enabled asset. Values come from the environment.
type CryptoAsset struct {
	ID             string
	Label          string
	Network        string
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
	Assets        []CryptoAsset
	ConfirmSecret string
	OrderTTL      time.Duration
	BotUsername   string
}

// GroupConfig selects the exclusive group for new bot accounts.
type GroupConfig struct {
	ID      int64
	IDSet   bool
	Name    string
	NameSet bool
}

type cryptoAssetConfig struct {
	ID             string `json:"id"`
	Label          string `json:"label"`
	Network        string `json:"network"`
	Address        string `json:"address"`
	BalancePerUnit string `json:"balance_per_unit"`
	Decimals       int32  `json:"decimals"`
}

// LoadFromEnv reads bot settings. An empty token disables the bot.
// Invalid settings return an error that does not include secret values.
func LoadFromEnv() (Config, error) {
	token := strings.TrimSpace(os.Getenv(envBotToken))
	if token == "" {
		return Config{}, nil
	}
	if strings.ContainsAny(token, " \t\r\n") {
		return Config{}, errors.New(envBotToken + " is invalid")
	}
	username, err := normalizeBotUsername(os.Getenv(envBotUsername))
	if err != nil {
		return Config{}, err
	}
	cfg := Config{Enabled: true, Token: token, OrderTTL: defaultOrderTTL, BotUsername: username}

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

	assets, err := loadAssets(os.Getenv(envCryptoAssets))
	if err != nil {
		return Config{}, err
	}
	cfg.Assets = assets
	cfg.ConfirmSecret = strings.TrimSpace(os.Getenv(envConfirmSecret))
	if len(assets) > 0 && cfg.ConfirmSecret == "" {
		return Config{}, errors.New(envConfirmSecret + " is required when crypto assets are enabled")
	}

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

func loadAssets(raw string) ([]CryptoAsset, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var rows []cryptoAssetConfig
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil, errors.New(envCryptoAssets + " is invalid")
	}
	if len(rows) > maxAssets {
		return nil, fmt.Errorf("%s accepts at most %d assets", envCryptoAssets, maxAssets)
	}
	assets := make([]CryptoAsset, 0, len(rows))
	seen := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		asset, err := normalizeAsset(row)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[asset.ID]; ok {
			return nil, errors.New(envCryptoAssets + " contains a duplicate id")
		}
		seen[asset.ID] = struct{}{}
		assets = append(assets, asset)
	}
	return assets, nil
}

func normalizeAsset(row cryptoAssetConfig) (CryptoAsset, error) {
	id := strings.TrimSpace(row.ID)
	if !validAssetID(id) {
		return CryptoAsset{}, errors.New(envCryptoAssets + " has an invalid id")
	}
	label := strings.TrimSpace(row.Label)
	network := strings.TrimSpace(row.Network)
	address := strings.TrimSpace(row.Address)
	if label == "" || len([]rune(label)) > 64 || network == "" || len([]rune(network)) > 64 || address == "" || len(address) > 256 {
		return CryptoAsset{}, errors.New(envCryptoAssets + " has an invalid asset")
	}
	if row.Decimals < 0 || row.Decimals > 18 {
		return CryptoAsset{}, errors.New(envCryptoAssets + " has invalid decimals")
	}
	perUnit, err := decimal.NewFromString(strings.TrimSpace(row.BalancePerUnit))
	if err != nil || !perUnit.IsPositive() {
		return CryptoAsset{}, errors.New(envCryptoAssets + " has an invalid balance_per_unit")
	}
	return CryptoAsset{
		ID:             id,
		Label:          label,
		Network:        network,
		Address:        address,
		BalancePerUnit: perUnit,
		Decimals:       row.Decimals,
	}, nil
}

func validAssetID(id string) bool {
	if id == "" || len(id) > 32 {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}

func normalizeBotUsername(raw string) (string, error) {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "@")
	if raw == "" {
		return defaultBotUsername, nil
	}
	if len(raw) < 5 || len(raw) > 32 {
		return "", errors.New(envBotUsername + " is invalid")
	}
	for _, r := range raw {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
			return "", errors.New(envBotUsername + " is invalid")
		}
	}
	return raw, nil
}

func validateWebhookURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return errors.New(envWebhookURL + " must be an https URL")
	}
	return nil
}

// AssetByID returns the enabled asset or false.
func (c Config) AssetByID(id string) (CryptoAsset, bool) {
	for _, asset := range c.Assets {
		if asset.ID == id {
			return asset, true
		}
	}
	return CryptoAsset{}, false
}
