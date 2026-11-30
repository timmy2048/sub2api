package telegram

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

type sqlStore struct {
	db *sql.DB
}

func newSQLStore(db *sql.DB) *sqlStore {
	return &sqlStore{db: db}
}

func (s *sqlStore) FindByTelegramUserID(ctx context.Context, telegramUserID int64) (*Account, error) {
	return s.queryAccount(ctx, `
		SELECT user_id, telegram_user_id, telegram_username, display_name, ui_language, pending_action, pending_payload
		FROM telegram_accounts
		WHERE telegram_user_id = $1
	`, telegramUserID)
}

func (s *sqlStore) FindByUserID(ctx context.Context, userID int64) (*Account, error) {
	return s.queryAccount(ctx, `
		SELECT user_id, telegram_user_id, telegram_username, display_name, ui_language, pending_action, pending_payload
		FROM telegram_accounts
		WHERE user_id = $1
	`, userID)
}

func (s *sqlStore) queryAccount(ctx context.Context, query string, arg any) (*Account, error) {
	if s == nil || s.db == nil {
		return nil, errAccountNotFound
	}
	var account Account
	var payload []byte
	err := s.db.QueryRowContext(ctx, query, arg).Scan(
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

func (s *sqlStore) Insert(ctx context.Context, account Account) error {
	payload, err := json.Marshal(map[string]string{"asset_id": account.PendingAssetID})
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO telegram_accounts (
			user_id, telegram_user_id, telegram_username, display_name, ui_language, pending_action, pending_payload
		) VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb)
		ON CONFLICT (telegram_user_id) DO NOTHING
	`, account.UserID, account.TelegramUserID, account.Username, account.DisplayName, normalizeLanguage(account.Language), account.PendingAction, string(payload))
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return errAccountExists
	}
	return nil
}

func (s *sqlStore) UpdateProfile(ctx context.Context, telegramUserID int64, username, displayName string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE telegram_accounts
		SET telegram_username = $2, display_name = $3, updated_at = NOW()
		WHERE telegram_user_id = $1
	`, telegramUserID, username, displayName)
	return err
}

func (s *sqlStore) UpdateLanguage(ctx context.Context, telegramUserID int64, language string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE telegram_accounts
		SET ui_language = $2, updated_at = NOW()
		WHERE telegram_user_id = $1
	`, telegramUserID, normalizeLanguage(language))
	return err
}

func (s *sqlStore) UpdatePending(ctx context.Context, telegramUserID int64, action, assetID string) error {
	payload, err := json.Marshal(map[string]string{"asset_id": assetID})
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		UPDATE telegram_accounts
		SET pending_action = $2, pending_payload = $3::jsonb, updated_at = NOW()
		WHERE telegram_user_id = $1
	`, telegramUserID, action, string(payload))
	return err
}

func (s *sqlStore) GroupByID(ctx context.Context, id int64) (Group, error) {
	return s.oneGroup(ctx, `
		SELECT id, name, is_exclusive, status
		FROM groups
		WHERE deleted_at IS NULL AND id = $1
	`, id)
}

func (s *sqlStore) GroupByName(ctx context.Context, name string) (Group, error) {
	if s == nil || s.db == nil {
		return Group{}, errGroupNotFound
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, is_exclusive, status
		FROM groups
		WHERE deleted_at IS NULL AND name = $1
		ORDER BY id
	`, name)
	if err != nil {
		return Group{}, err
	}
	defer func() { _ = rows.Close() }()
	var found Group
	count := 0
	for rows.Next() {
		count++
		if count > 1 {
			return Group{}, errGroupAmbiguous
		}
		var status string
		if err := rows.Scan(&found.ID, &found.Name, &found.Exclusive, &status); err != nil {
			return Group{}, err
		}
		found.Active = strings.EqualFold(status, "active")
	}
	if err := rows.Err(); err != nil {
		return Group{}, err
	}
	if count == 0 {
		return Group{}, errGroupNotFound
	}
	return found, nil
}

func (s *sqlStore) oneGroup(ctx context.Context, query string, arg any) (Group, error) {
	if s == nil || s.db == nil {
		return Group{}, errGroupNotFound
	}
	var group Group
	var status string
	err := s.db.QueryRowContext(ctx, query, arg).Scan(&group.ID, &group.Name, &group.Exclusive, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return Group{}, errGroupNotFound
	}
	if err != nil {
		return Group{}, err
	}
	group.Active = strings.EqualFold(status, "active")
	return group, nil
}

func pendingAssetID(payload []byte) string {
	if len(payload) == 0 {
		return ""
	}
	var decoded map[string]string
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return ""
	}
	return decoded["asset_id"]
}
