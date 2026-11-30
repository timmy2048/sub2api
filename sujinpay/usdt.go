package sujinpay

import (
	"context"
	"os"
	"strings"
	"sync"
)

const (
	ChainEthereum = "ethereum"
	ChainBSC      = "bsc"
	ChainPolygon  = "polygon"
)

// ChainInfo is the part of a website USDT chain the bot shows on an invoice.
type ChainInfo struct {
	ID       string
	Name     string
	Decimals int
}

// Chains is keyed by ethereum, bsc, and polygon. Asset ids are usdt-<chain>.
var Chains = map[string]ChainInfo{
	ChainEthereum: {ID: ChainEthereum, Name: "Ethereum", Decimals: 6},
	ChainBSC:      {ID: ChainBSC, Name: "BNB Chain", Decimals: 18},
	ChainPolygon:  {ID: ChainPolygon, Name: "Polygon", Decimals: 6},
}

// Config holds the website USDT settings the bot reads. The receive address
// comes from the process environment.
type Config struct {
	USDTReceiveAddress string
}

// ConfigFromEnv reads SUJIN_USDT_RECEIVE_ADDRESS. An empty value leaves top-up off.
func ConfigFromEnv() Config {
	return Config{USDTReceiveAddress: strings.TrimSpace(os.Getenv("SUJIN_USDT_RECEIVE_ADDRESS"))}
}

// USDTReady reports whether that address is a 0x address of 40 hex characters.
func USDTReady() bool {
	_, err := normalizeAddress(ConfigFromEnv().USDTReceiveAddress)
	return err == nil
}

func normalizeAddress(raw string) (string, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if !strings.HasPrefix(raw, "0x") || len(raw) != 42 {
		return "", errNotAddress
	}
	for _, r := range raw[2:] {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return "", errNotAddress
		}
	}
	return raw, nil
}

// TelegramTopUpCredit is one Telegram invoice the website watcher just credited.
type TelegramTopUpCredit struct {
	OrderID    int64
	UserID     int64
	USDCents   int64
	Chain      string
	TxHash     string
	OutTradeNo string
}

// TelegramTopUpHook receives a credited Telegram invoice.
type TelegramTopUpHook func(ctx context.Context, credit TelegramTopUpCredit)

var (
	errNotAddress = errString("receive address is not configured")

	hookMu sync.Mutex
	hook   TelegramTopUpHook
)

type errString string

func (e errString) Error() string { return string(e) }

// SetTelegramTopUpHook registers the bot notification. A nil hook clears it.
func SetTelegramTopUpHook(next TelegramTopUpHook) {
	hookMu.Lock()
	hook = next
	hookMu.Unlock()
}

// NotifyTelegramTopUp delivers a credited invoice to the registered hook.
func NotifyTelegramTopUp(ctx context.Context, credit TelegramTopUpCredit) {
	if ctx == nil {
		ctx = context.Background()
	}
	hookMu.Lock()
	current := hook
	hookMu.Unlock()
	if current == nil {
		return
	}
	defer func() { _ = recover() }()
	current(ctx, credit)
}
