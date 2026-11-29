package telegram

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type sqlTxKey struct{}

type sqlBinder struct {
	db *sql.DB
}

func newSQLBinder(db *sql.DB) *sqlBinder {
	return &sqlBinder{db: db}
}

func (b *sqlBinder) Issue(ctx context.Context, userID int64) (BindTicket, error) {
	tx, err := b.begin(ctx)
	if err != nil {
		return BindTicket{}, err
	}
	defer func() { _ = tx.Rollback() }()
	ticket, err := issueBind(withSQLTx(ctx, tx), b, userID, time.Now())
	if err != nil {
		return BindTicket{}, err
	}
	if err := tx.Commit(); err != nil {
		return BindTicket{}, err
	}
	return ticket, nil
}

func (b *sqlBinder) Complete(ctx context.Context, identity Identity, code string, groupID int64) (Account, *service.User, bool, error) {
	tx, err := b.begin(ctx)
	if err != nil {
		return Account{}, nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	account, user, already, err := applyBind(withSQLTx(ctx, tx), b, identity, code, groupID, time.Now())
	if err != nil {
		return Account{}, nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return Account{}, nil, false, err
	}
	return account, user, already, nil
}

func (b *sqlBinder) Status(ctx context.Context, userID int64) (BindStatus, error) {
	if b == nil || b.db == nil {
		return BindStatus{}, errBindUnavailable
	}
	return boundStatus(ctx, b.db, userID)
}

func (b *sqlBinder) begin(ctx context.Context) (*sql.Tx, error) {
	if b == nil || b.db == nil {
		return nil, errBindUnavailable
	}
	return b.db.BeginTx(ctx, nil)
}

func withSQLTx(ctx context.Context, tx *sql.Tx) context.Context {
	return context.WithValue(ctx, sqlTxKey{}, tx)
}

func (b *sqlBinder) tx(ctx context.Context) (*sql.Tx, error) {
	tx, _ := ctx.Value(sqlTxKey{}).(*sql.Tx)
	if tx == nil {
		return nil, errBindUnavailable
	}
	return tx, nil
}

func (b *sqlBinder) GetUser(ctx context.Context, id int64) (*service.User, error) {
	tx, err := b.tx(ctx)
	if err != nil {
		return nil, err
	}
	var user service.User
	err = tx.QueryRowContext(ctx, `
		SELECT id, email, username, balance, frozen_balance, status, signup_source
		FROM users
		WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(&user.ID, &user.Email, &user.Username, &user.Balance, &user.FrozenBalance, &user.Status, &user.SignupSource)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errBindUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (b *sqlBinder) FindTelegram(ctx context.Context, telegramUserID int64) (*Account, error) {
	tx, err := b.tx(ctx)
	if err != nil {
		return nil, err
	}
	return queryTelegramAccount(ctx, tx, `WHERE telegram_user_id = $1`, telegramUserID)
}

func (b *sqlBinder) FindByWebsiteUser(ctx context.Context, userID int64) (*Account, error) {
	tx, err := b.tx(ctx)
	if err != nil {
		return nil, err
	}
	return queryTelegramAccount(ctx, tx, `WHERE user_id = $1`, userID)
}

func (b *sqlBinder) InsertTelegram(ctx context.Context, account Account) error {
	tx, err := b.tx(ctx)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO telegram_accounts (
			user_id, telegram_user_id, telegram_username, display_name, ui_language, pending_action, pending_payload
		) VALUES ($1, $2, $3, $4, $5, '', '{}'::jsonb)
	`, account.UserID, account.TelegramUserID, account.Username, account.DisplayName, normalizeLanguage(account.Language))
	if isUniqueViolation(err) {
		return errAccountExists
	}
	return err
}

func (b *sqlBinder) UpdateTelegramProfile(ctx context.Context, telegramUserID int64, username, displayName string) error {
	tx, err := b.tx(ctx)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE telegram_accounts
		SET telegram_username = $2, display_name = $3, pending_action = '', pending_payload = '{}'::jsonb, updated_at = NOW()
		WHERE telegram_user_id = $1
	`, telegramUserID, username, displayName)
	return err
}

func (b *sqlBinder) GrantGroup(ctx context.Context, userID, groupID int64) error {
	if groupID <= 0 {
		return nil
	}
	tx, err := b.tx(ctx)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO user_allowed_groups (user_id, group_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING
	`, userID, groupID)
	return err
}

func (b *sqlBinder) AbsorbNative(ctx context.Context, sourceID, targetID, telegramUserID, groupID int64, username, displayName string) error {
	tx, err := b.tx(ctx)
	if err != nil {
		return err
	}
	target, err := b.GetUser(ctx, targetID)
	if err != nil {
		return err
	}
	return absorbNativeAccount(ctx, tx, absorbParams{
		SourceID:       sourceID,
		TargetID:       targetID,
		TelegramUserID: telegramUserID,
		GroupID:        groupID,
		Email:          target.Email,
		Name:           truncateRunes(target.Username, 100),
		TGUsername:     username,
		DisplayName:    displayName,
	})
}

func (b *sqlBinder) LookupCode(ctx context.Context, codeHash string, now time.Time) (int64, error) {
	tx, err := b.tx(ctx)
	if err != nil {
		return 0, err
	}
	var userID int64
	var expires time.Time
	var consumed sql.NullTime
	err = tx.QueryRowContext(ctx, `
		SELECT user_id, expires_at, consumed_at
		FROM telegram_bind_codes
		WHERE code_hash = $1
	`, codeHash).Scan(&userID, &expires, &consumed)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errBindInvalid
	}
	if err != nil {
		return 0, err
	}
	if consumed.Valid || !expires.After(now) {
		return 0, errBindInvalid
	}
	return userID, nil
}

func (b *sqlBinder) ConsumeCode(ctx context.Context, codeHash string, now time.Time) error {
	tx, err := b.tx(ctx)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE telegram_bind_codes
		SET consumed_at = $2
		WHERE code_hash = $1 AND consumed_at IS NULL AND expires_at > $2
	`, codeHash, now)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return errBindInvalid
	}
	return nil
}

func (b *sqlBinder) SaveCode(ctx context.Context, userID int64, codeHash string, expires time.Time) error {
	tx, err := b.tx(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM telegram_bind_codes
		WHERE user_id = $1
	`, userID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO telegram_bind_codes (code_hash, user_id, expires_at)
		VALUES ($1, $2, $3)
	`, codeHash, userID, expires)
	return err
}

func (b *sqlBinder) BoundStatus(ctx context.Context, userID int64) (BindStatus, error) {
	tx, err := b.tx(ctx)
	if err != nil {
		return BindStatus{}, err
	}
	return boundStatus(ctx, tx, userID)
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func boundStatus(ctx context.Context, queryer queryRower, userID int64) (BindStatus, error) {
	var status BindStatus
	err := queryer.QueryRowContext(ctx, `
		SELECT telegram_user_id, telegram_username
		FROM telegram_accounts
		WHERE user_id = $1
	`, userID).Scan(&status.TelegramUserID, &status.TelegramUsername)
	if errors.Is(err, sql.ErrNoRows) {
		return BindStatus{}, nil
	}
	if err != nil {
		return BindStatus{}, err
	}
	status.Bound = true
	return status, nil
}

func queryTelegramAccount(ctx context.Context, queryer queryRower, where string, arg any) (*Account, error) {
	var account Account
	var payload []byte
	err := queryer.QueryRowContext(ctx, `
		SELECT user_id, telegram_user_id, telegram_username, display_name, ui_language, pending_action, pending_payload
		FROM telegram_accounts
		`+where, arg).Scan(
		&account.UserID,
		&account.TelegramUserID,
		&account.Username,
		&account.DisplayName,
		&account.Language,
		&account.PendingAction,
		&payload,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errAccountNotFound
	}
	if err != nil {
		return nil, err
	}
	account.PendingAssetID = pendingAssetID(payload)
	account.Language = normalizeLanguage(account.Language)
	return &account, nil
}

func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505"
}

type absorbParams struct {
	SourceID       int64
	TargetID       int64
	TelegramUserID int64
	GroupID        int64
	Email          string
	Name           string
	TGUsername     string
	DisplayName    string
}

type absorbStep struct {
	Name  string
	Query string
	Need  int64
}

// nativeAbsorbSteps moves a telegram-native user's balance, orders, and API
// keys onto the website user, then deletes the telegram-native users row.
// Need is the required row count. Zero means any count is accepted.
func nativeAbsorbSteps() []absorbStep {
	return []absorbStep{
		{Name: "balance", Need: 1, Query: `
			UPDATE users AS t
			SET balance = t.balance + s.balance,
				frozen_balance = t.frozen_balance + s.frozen_balance,
				updated_at = NOW()
			FROM users AS s
			WHERE t.id = $1
			  AND s.id = $2
			  AND t.deleted_at IS NULL
			  AND s.deleted_at IS NULL
			  AND t.id <> s.id
			  AND t.status = 'active'
			  AND (
					s.signup_source = 'telegram'
					OR lower(s.email) LIKE '%@telegram.sujin.invalid'
			  )
			  AND NOT (
					t.signup_source = 'telegram'
					OR lower(t.email) LIKE '%@telegram.sujin.invalid'
			  )`},
		{Name: "api_keys", Query: `
			UPDATE api_keys SET user_id = $1, updated_at = NOW() WHERE user_id = $2`},
		{Name: "payment_orders", Query: `
			UPDATE payment_orders
			SET user_id = $1, user_email = $3, user_name = $4, updated_at = NOW()
			WHERE user_id = $2`},
		{Name: "usage_logs", Query: `
			UPDATE usage_logs SET user_id = $1 WHERE user_id = $2`},
		{Name: "billing_usage_entries", Query: `
			UPDATE billing_usage_entries SET user_id = $1 WHERE user_id = $2`},
		{Name: "redeem_codes", Query: `
			UPDATE redeem_codes SET used_by = $1 WHERE used_by = $2`},
		{Name: "user_subscriptions_conflicts", Query: `
			DELETE FROM user_subscriptions AS s
			USING user_subscriptions AS t
			WHERE s.user_id = $2 AND t.user_id = $1 AND s.group_id = t.group_id`},
		{Name: "user_subscriptions", Query: `
			UPDATE user_subscriptions SET user_id = $1, updated_at = NOW() WHERE user_id = $2`},
		{Name: "promo_code_usages_conflicts", Query: `
			DELETE FROM promo_code_usages AS s
			USING promo_code_usages AS t
			WHERE s.user_id = $2 AND t.user_id = $1 AND s.promo_code_id = t.promo_code_id`},
		{Name: "promo_code_usages", Query: `
			UPDATE promo_code_usages SET user_id = $1 WHERE user_id = $2`},
		{Name: "user_platform_quotas_usage", Query: `
			UPDATE user_platform_quotas AS t
			SET daily_usage_usd = t.daily_usage_usd + s.daily_usage_usd,
				weekly_usage_usd = t.weekly_usage_usd + s.weekly_usage_usd,
				monthly_usage_usd = t.monthly_usage_usd + s.monthly_usage_usd,
				updated_at = NOW()
			FROM user_platform_quotas AS s
			WHERE t.user_id = $1 AND s.user_id = $2
			  AND t.platform = s.platform
			  AND t.deleted_at IS NULL
			  AND s.deleted_at IS NULL`},
		{Name: "user_platform_quotas_conflicts", Query: `
			DELETE FROM user_platform_quotas AS s
			USING user_platform_quotas AS t
			WHERE s.user_id = $2 AND t.user_id = $1
			  AND s.platform = t.platform
			  AND s.deleted_at IS NULL
			  AND t.deleted_at IS NULL`},
		{Name: "user_platform_quotas", Query: `
			UPDATE user_platform_quotas SET user_id = $1, updated_at = NOW() WHERE user_id = $2`},
		{Name: "rate_conflicts", Query: `
			DELETE FROM user_group_rate_multipliers AS s
			USING user_group_rate_multipliers AS t
			WHERE s.user_id = $2 AND t.user_id = $1 AND s.group_id = t.group_id`},
		{Name: "rate_multipliers", Query: `
			UPDATE user_group_rate_multipliers SET user_id = $1, updated_at = NOW() WHERE user_id = $2`},
		{Name: "affiliate_inviter", Query: `
			UPDATE user_affiliates
			SET inviter_id = $1, updated_at = NOW()
			WHERE inviter_id = $2 AND user_id <> $2`},
		{Name: "affiliate_quota", Query: `
			UPDATE user_affiliates AS t
			SET aff_count = t.aff_count + s.aff_count,
				aff_quota = t.aff_quota + s.aff_quota,
				aff_history_quota = t.aff_history_quota + s.aff_history_quota,
				updated_at = NOW()
			FROM user_affiliates AS s
			WHERE t.user_id = $1 AND s.user_id = $2`},
		{Name: "affiliate_delete_source", Query: `
			DELETE FROM user_affiliates AS s
			USING user_affiliates AS t
			WHERE s.user_id = $2 AND t.user_id = $1`},
		{Name: "affiliate_reassign", Query: `
			UPDATE user_affiliates SET user_id = $1, updated_at = NOW() WHERE user_id = $2`},
		{Name: "affiliate_ledger_user", Query: `
			UPDATE user_affiliate_ledger SET user_id = $1, updated_at = NOW() WHERE user_id = $2`},
		{Name: "affiliate_ledger_source", Query: `
			UPDATE user_affiliate_ledger SET source_user_id = $1, updated_at = NOW() WHERE source_user_id = $2`},
		{Name: "batch_image_jobs", Query: `
			UPDATE batch_image_jobs SET user_id = $1, updated_at = NOW() WHERE user_id = $2`},
		{Name: "allowed_groups", Query: `
			INSERT INTO user_allowed_groups (user_id, group_id)
			SELECT $1, group_id FROM user_allowed_groups WHERE user_id = $2
			ON CONFLICT DO NOTHING`},
		{Name: "telegram_account", Need: 1, Query: `
			UPDATE telegram_accounts
			SET user_id = $1,
				telegram_username = $4,
				display_name = $5,
				pending_action = '',
				pending_payload = '{}'::jsonb,
				updated_at = NOW()
			WHERE telegram_user_id = $2 AND user_id = $3`},
		{Name: "delete_source", Need: 1, Query: `
			DELETE FROM users
			WHERE id = $1
			  AND deleted_at IS NULL
			  AND (
					signup_source = 'telegram'
					OR lower(email) LIKE '%@telegram.sujin.invalid'
			  )`},
	}
}

func absorbNativeAccount(ctx context.Context, tx *sql.Tx, params absorbParams) error {
	for _, step := range nativeAbsorbSteps() {
		if step.Name == "grant_group" {
			continue
		}
		result, err := tx.ExecContext(ctx, step.Query, absorbArgs(step.Name, params)...)
		if err != nil {
			return err
		}
		if step.Need > 0 {
			affected, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if affected != step.Need {
				return errBindConflict
			}
		}
	}
	if params.GroupID > 0 {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO user_allowed_groups (user_id, group_id)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING
		`, params.TargetID, params.GroupID); err != nil {
			return err
		}
	}
	return nil
}

func absorbArgs(name string, params absorbParams) []any {
	switch name {
	case "payment_orders":
		return []any{params.TargetID, params.SourceID, params.Email, params.Name}
	case "telegram_account":
		return []any{params.TargetID, params.TelegramUserID, params.SourceID, params.TGUsername, params.DisplayName}
	case "delete_source":
		return []any{params.SourceID}
	default:
		return []any{params.TargetID, params.SourceID}
	}
}
