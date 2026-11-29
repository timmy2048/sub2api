package telegram

import (
	"context"
	"errors"
	"sync"
)

var (
	errAccountNotFound = errors.New("telegram account not found")
	errAccountExists   = errors.New("telegram account already exists")
)

// Account is the link between a Telegram user and a backend user.
type Account struct {
	UserID         int64
	TelegramUserID int64
	Username       string
	DisplayName    string
	Language       string
	PendingAction  string
	PendingAssetID string
}

// AccountStore persists Telegram accounts. Language is interface state only.
type AccountStore interface {
	FindByTelegramUserID(ctx context.Context, telegramUserID int64) (*Account, error)
	Insert(ctx context.Context, account Account) error
	UpdateProfile(ctx context.Context, telegramUserID int64, username, displayName string) error
	UpdateLanguage(ctx context.Context, telegramUserID int64, language string) error
	UpdatePending(ctx context.Context, telegramUserID int64, action, assetID string) error
}

type memoryStore struct {
	mu       sync.Mutex
	accounts map[int64]Account
}

func newMemoryStore() *memoryStore {
	return &memoryStore{accounts: make(map[int64]Account)}
}

func (s *memoryStore) FindByTelegramUserID(_ context.Context, telegramUserID int64) (*Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	account, ok := s.accounts[telegramUserID]
	if !ok {
		return nil, errAccountNotFound
	}
	copy := account
	return &copy, nil
}

func (s *memoryStore) Insert(_ context.Context, account Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.accounts[account.TelegramUserID]; ok {
		return errAccountExists
	}
	for _, existing := range s.accounts {
		if existing.UserID == account.UserID {
			return errAccountExists
		}
	}
	s.accounts[account.TelegramUserID] = account
	return nil
}

func (s *memoryStore) UpdateProfile(_ context.Context, telegramUserID int64, username, displayName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	account, ok := s.accounts[telegramUserID]
	if !ok {
		return errAccountNotFound
	}
	account.Username = username
	account.DisplayName = displayName
	s.accounts[telegramUserID] = account
	return nil
}

func (s *memoryStore) UpdateLanguage(_ context.Context, telegramUserID int64, language string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	account, ok := s.accounts[telegramUserID]
	if !ok {
		return errAccountNotFound
	}
	account.Language = language
	s.accounts[telegramUserID] = account
	return nil
}

func (s *memoryStore) FindByUserID(_ context.Context, userID int64) (*Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, account := range s.accounts {
		if account.UserID == userID {
			copy := account
			return &copy, nil
		}
	}
	return nil, errAccountNotFound
}

func (s *memoryStore) ReassignUser(_ context.Context, telegramUserID, userID int64, username, displayName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	account, ok := s.accounts[telegramUserID]
	if !ok {
		return errAccountNotFound
	}
	for id, other := range s.accounts {
		if id != telegramUserID && other.UserID == userID {
			return errAccountExists
		}
	}
	account.UserID = userID
	account.Username = username
	account.DisplayName = displayName
	account.PendingAction = ""
	account.PendingAssetID = ""
	s.accounts[telegramUserID] = account
	return nil
}

func (s *memoryStore) UpdatePending(_ context.Context, telegramUserID int64, action, assetID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	account, ok := s.accounts[telegramUserID]
	if !ok {
		return errAccountNotFound
	}
	account.PendingAction = action
	account.PendingAssetID = assetID
	s.accounts[telegramUserID] = account
	return nil
}
