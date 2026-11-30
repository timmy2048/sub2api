package service

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	sujinpay "github.com/timmy2048/sujinai-site/payment"
)

func TestTelegramUSDTReserveFloorsAtFiveCents(t *testing.T) {
	ctx := context.Background()
	client := newTelegramUSDTTestClient(t)
	svc := &PaymentService{entClient: client}

	var got []int64
	for i := 0; i < 6; i++ {
		user := seedTelegramUSDTUser(t, ctx, client, "slot")
		invoice := mustTelegramUSDTInvoice(t, ctx, svc, user, 10, sujinpay.ChainEthereum)
		order := reloadTelegramUSDTOrder(t, ctx, client, invoice.OrderID)
		payable := sujinpay.OrderPayableCents(order.ProviderSnapshot, order.Amount)
		got = append(got, payable)
		requireStoredUSDTPayable(t, order, sujinpay.ChainEthereum, 1000, payable, sujinpay.FormatUSDCents(payable))
		require.Equal(t, sujinpay.FormatUSDCents(payable), invoice.CryptoAmount)
		require.InDelta(t, sujinpay.CentsToUSD(payable), invoice.BalanceCredit, 0.0001)
		require.WithinDuration(t, time.Now().Add(sujinpay.USDTPayWindow), invoice.ExpiresAt, 5*time.Second)
	}
	require.Equal(t, []int64{1000, 999, 998, 997, 996, 995}, got)

	_, err := svc.CreateTelegramCryptoInvoice(ctx, telegramUSDTInvoiceInput(seedTelegramUSDTUser(t, ctx, client, "busy"), 10, sujinpay.ChainEthereum))
	requireUSDTAmountBusy(t, err)

	other := seedTelegramUSDTUser(t, ctx, client, "bsc")
	bsc := mustTelegramUSDTInvoice(t, ctx, svc, other, 10, sujinpay.ChainBSC)
	require.Equal(t, "10.00", bsc.CryptoAmount)
}

func TestTelegramUSDTReserveDoesNotDecrementOneDollar(t *testing.T) {
	ctx := context.Background()
	client := newTelegramUSDTTestClient(t)
	svc := &PaymentService{entClient: client}

	first := mustTelegramUSDTInvoice(t, ctx, svc, seedTelegramUSDTUser(t, ctx, client, "min"), 1, sujinpay.ChainPolygon)
	require.Equal(t, "1.00", first.CryptoAmount)
	order := reloadTelegramUSDTOrder(t, ctx, client, first.OrderID)
	requireStoredUSDTPayable(t, order, sujinpay.ChainPolygon, 100, 100, "1.00")

	_, err := svc.CreateTelegramCryptoInvoice(ctx, telegramUSDTInvoiceInput(seedTelegramUSDTUser(t, ctx, client, "min2"), 1, sujinpay.ChainPolygon))
	requireUSDTAmountBusy(t, err)

	_, err = svc.CreateTelegramCryptoInvoice(ctx, telegramUSDTInvoiceInput(seedTelegramUSDTUser(t, ctx, client, "below"), 0.5, sujinpay.ChainPolygon))
	var app *infraerrors.ApplicationError
	require.ErrorAs(t, err, &app)
	require.Equal(t, "AMOUNT_TOO_SMALL", app.Reason)
}

func TestTelegramUSDTReserveSkipsOpenWebsiteOrder(t *testing.T) {
	ctx := context.Background()
	client := newTelegramUSDTTestClient(t)
	svc := &PaymentService{entClient: client}
	holdWebsiteUSDT(t, ctx, client, seedTelegramUSDTUser(t, ctx, client, "site"), sujinpay.ChainEthereum, 1000, time.Now().Add(time.Hour))

	invoice := mustTelegramUSDTInvoice(t, ctx, svc, seedTelegramUSDTUser(t, ctx, client, "bot"), 10, sujinpay.ChainEthereum)
	require.Equal(t, "9.99", invoice.CryptoAmount)
	order := reloadTelegramUSDTOrder(t, ctx, client, invoice.OrderID)
	requireStoredUSDTPayable(t, order, sujinpay.ChainEthereum, 1000, 999, "9.99")
}

func TestTelegramUSDTReserveReleasesExpiredHold(t *testing.T) {
	ctx := context.Background()
	client := newTelegramUSDTTestClient(t)
	svc := &PaymentService{entClient: client}
	expired := holdTelegramUSDT(t, ctx, client, seedTelegramUSDTUser(t, ctx, client, "old"), sujinpay.ChainEthereum, 1000, time.Now().Add(-time.Minute), "usdt-ethereum", "USDT")

	invoice := mustTelegramUSDTInvoice(t, ctx, svc, seedTelegramUSDTUser(t, ctx, client, "new"), 10, sujinpay.ChainEthereum)
	require.Equal(t, "10.00", invoice.CryptoAmount)
	reloaded, err := client.PaymentOrder.Get(ctx, expired.ID)
	require.NoError(t, err)
	require.Equal(t, OrderStatusCancelled, reloaded.Status)
}

func TestTelegramUSDTReserveRetriesUniqueIndexConflict(t *testing.T) {
	ctx := context.Background()
	client := newTelegramUSDTTestClient(t)
	svc := &PaymentService{entClient: client}
	blocker := holdTelegramUSDT(t, ctx, client, seedTelegramUSDTUser(t, ctx, client, "hidden"), sujinpay.ChainEthereum, 1000, time.Now().Add(time.Hour), "other", "other")
	got, ok := telegramUSDTOrderChain(blocker)
	require.False(t, ok)
	require.Empty(t, got)

	invoice := mustTelegramUSDTInvoice(t, ctx, svc, seedTelegramUSDTUser(t, ctx, client, "retry"), 10, sujinpay.ChainEthereum)
	require.Equal(t, "9.99", invoice.CryptoAmount)
	order := reloadTelegramUSDTOrder(t, ctx, client, invoice.OrderID)
	requireStoredUSDTPayable(t, order, sujinpay.ChainEthereum, 1000, 999, "9.99")
	still, err := client.PaymentOrder.Get(ctx, blocker.ID)
	require.NoError(t, err)
	require.Equal(t, OrderStatusPending, still.Status)
}

func newTelegramUSDTTestClient(t *testing.T) *dbent.Client {
	t.Helper()
	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	db, err := sql.Open("sqlite", "file:"+name+"?mode=memory&cache=shared&_fk=1")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec("PRAGMA foreign_keys = ON")
	require.NoError(t, err)

	drv := entsql.OpenDB(dialect.SQLite, db)
	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(drv)))
	t.Cleanup(func() { _ = client.Close() })
	_, err = db.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS payment_orders_usdt_open_payable_uidx
		ON payment_orders (
			json_extract(provider_snapshot, '$.chain'),
			json_extract(provider_snapshot, '$.payable_cents')
		)
		WHERE status = 'PENDING'
		  AND payment_type IN ('usdt', 'telegram_crypto')
		  AND coalesce(json_extract(provider_snapshot, '$.payable_cents'), '') <> ''
	`)
	require.NoError(t, err)
	return client
}

func seedTelegramUSDTUser(t *testing.T, ctx context.Context, client *dbent.Client, name string) *dbent.User {
	t.Helper()
	user, err := client.User.Create().
		SetEmail(name + "-" + strconv.FormatInt(time.Now().UnixNano(), 10) + "@example.com").
		SetPasswordHash("hash").
		SetUsername(name).
		Save(ctx)
	require.NoError(t, err)
	return user
}

func telegramUSDTInvoiceInput(user *dbent.User, amount float64, chain string) TelegramCryptoInvoice {
	info := sujinpay.Chains[chain]
	return TelegramCryptoInvoice{
		UserID:        user.ID,
		UserEmail:     user.Email,
		UserName:      user.Username,
		BalanceCredit: amount,
		CryptoAmount:  sujinpay.FormatUSDCents(sujinpay.USDToCents(amount)),
		AssetID:       "usdt-" + chain,
		AssetLabel:    "USDT",
		Network:       info.Name,
		Chain:         chain,
		Address:       "0x0000000000000000000000000000000000000001",
		ExpiresAt:     time.Now().Add(time.Hour),
	}
}

func mustTelegramUSDTInvoice(t *testing.T, ctx context.Context, svc *PaymentService, user *dbent.User, amount float64, chain string) *TelegramCryptoInvoiceResult {
	t.Helper()
	invoice, err := svc.CreateTelegramCryptoInvoice(ctx, telegramUSDTInvoiceInput(user, amount, chain))
	require.NoError(t, err)
	require.NotNil(t, invoice)
	return invoice
}

func reloadTelegramUSDTOrder(t *testing.T, ctx context.Context, client *dbent.Client, id int64) *dbent.PaymentOrder {
	t.Helper()
	order, err := client.PaymentOrder.Get(ctx, id)
	require.NoError(t, err)
	return order
}

func requireStoredUSDTPayable(t *testing.T, order *dbent.PaymentOrder, chain string, requested, payable int64, crypto string) {
	t.Helper()
	require.Equal(t, chain, order.ProviderSnapshot["chain"])
	require.Equal(t, strconv.FormatInt(requested, 10), order.ProviderSnapshot["requested_cents"])
	require.Equal(t, strconv.FormatInt(payable, 10), order.ProviderSnapshot["payable_cents"])
	require.Equal(t, crypto, order.ProviderSnapshot["crypto_amount"])
	require.InDelta(t, sujinpay.CentsToUSD(payable), order.Amount, 0.001)
	require.InDelta(t, sujinpay.CentsToUSD(payable), order.PayAmount, 0.001)
	require.Equal(t, payable, sujinpay.OrderPayableCents(order.ProviderSnapshot, order.Amount))
	require.Equal(t, requested, sujinpay.OrderRequestedCents(order.ProviderSnapshot, order.Amount))
}

func requireUSDTAmountBusy(t *testing.T, err error) {
	t.Helper()
	var app *infraerrors.ApplicationError
	require.ErrorAs(t, err, &app)
	require.Equal(t, sujinpay.USDTAmountBusyReason, app.Reason)
}

func holdWebsiteUSDT(t *testing.T, ctx context.Context, client *dbent.Client, user *dbent.User, chain string, cents int64, expires time.Time) {
	t.Helper()
	_, err := client.PaymentOrder.Create().
		SetUserID(user.ID).
		SetUserEmail(user.Email).
		SetUserName(user.Username).
		SetAmount(sujinpay.CentsToUSD(cents)).
		SetPayAmount(sujinpay.CentsToUSD(cents)).
		SetFeeRate(0).
		SetRechargeCode("site-hold").
		SetOutTradeNo("site-hold-" + strconv.FormatInt(time.Now().UnixNano(), 10)).
		SetPaymentType(sujinpay.PaymentTypeUSDT).
		SetPaymentTradeNo("").
		SetOrderType("balance").
		SetStatus(OrderStatusPending).
		SetExpiresAt(expires).
		SetClientIP("").
		SetSrcHost("sujinai.com").
		SetQrCode(chain).
		SetProviderSnapshot(map[string]any{
			"chain":           chain,
			"payable_cents":   strconv.FormatInt(cents, 10),
			"requested_cents": strconv.FormatInt(cents, 10),
			"crypto_amount":   sujinpay.FormatUSDCents(cents),
		}).
		Save(ctx)
	require.NoError(t, err)
}

func holdTelegramUSDT(t *testing.T, ctx context.Context, client *dbent.Client, user *dbent.User, chain string, cents int64, expires time.Time, assetID, assetLabel string) *dbent.PaymentOrder {
	t.Helper()
	order, err := client.PaymentOrder.Create().
		SetUserID(user.ID).
		SetUserEmail(user.Email).
		SetUserName(user.Username).
		SetAmount(sujinpay.CentsToUSD(cents)).
		SetPayAmount(sujinpay.CentsToUSD(cents)).
		SetFeeRate(0).
		SetRechargeCode("tg-hold").
		SetOutTradeNo("tg-hold-" + strconv.FormatInt(time.Now().UnixNano(), 10)).
		SetPaymentType(sujinpay.PaymentTypeTelegramCrypto).
		SetPaymentTradeNo("").
		SetOrderType("balance").
		SetStatus(OrderStatusPending).
		SetExpiresAt(expires).
		SetClientIP("").
		SetSrcHost("telegram").
		SetProviderSnapshot(map[string]any{
			"channel":         "telegram",
			"chain":           chain,
			"network":         sujinpay.Chains[chain].Name,
			"asset_id":        assetID,
			"asset_label":     assetLabel,
			"payable_cents":   strconv.FormatInt(cents, 10),
			"requested_cents": strconv.FormatInt(cents, 10),
			"crypto_amount":   sujinpay.FormatUSDCents(cents),
			"address":         "0x0000000000000000000000000000000000000001",
		}).
		Save(ctx)
	require.NoError(t, err)
	return order
}
