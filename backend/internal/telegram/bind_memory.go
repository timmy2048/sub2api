package telegram

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type assetLink struct {
	ID     int64
	UserID int64
	Name   string
}

// memoryAssets is the in-memory stand-in for API keys and payment orders.
type memoryAssets struct {
	mu     sync.Mutex
	keys   []assetLink
	orders []assetLink
}

func newMemoryAssets() *memoryAssets {
	return &memoryAssets{}
}

func (a *memoryAssets) addKey(userID int64, name string) assetLink {
	a.mu.Lock()
	defer a.mu.Unlock()
	link := assetLink{ID: int64(len(a.keys) + 1), UserID: userID, Name: name}
	a.keys = append(a.keys, link)
	return link
}

func (a *memoryAssets) addOrder(userID int64) assetLink {
	a.mu.Lock()
	defer a.mu.Unlock()
	link := assetLink{ID: int64(len(a.orders) + 1), UserID: userID}
	a.orders = append(a.orders, link)
	return link
}

func (a *memoryAssets) snapshot() (keys []assetLink, orders []assetLink) {
	a.mu.Lock()
	defer a.mu.Unlock()
	keys = append([]assetLink(nil), a.keys...)
	orders = append([]assetLink(nil), a.orders...)
	return keys, orders
}

func (a *memoryAssets) move(sourceID, targetID int64) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.keys {
		if a.keys[i].UserID == sourceID {
			a.keys[i].UserID = targetID
		}
	}
	for i := range a.orders {
		if a.orders[i].UserID == sourceID {
			a.orders[i].UserID = targetID
		}
	}
}

// bindUsers is the user book the in-memory binder mutates.
type bindUsers interface {
	GetByID(ctx context.Context, id int64) (*service.User, error)
	AddBalanceFrom(ctx context.Context, sourceID, targetID int64) error
	DeleteUser(ctx context.Context, id int64) error
	CopyGroups(ctx context.Context, sourceID, targetID, extraGroupID int64) error
	GrantGroup(ctx context.Context, userID, groupID int64) error
}

type storedCode struct {
	UserID    int64
	ExpiresAt time.Time
	Consumed  bool
}

type memoryBinder struct {
	mu     sync.Mutex
	users  bindUsers
	store  *memoryStore
	assets *memoryAssets
	codes  map[string]storedCode
	now    func() time.Time
}

func newMemoryBinder(users bindUsers, store *memoryStore, assets *memoryAssets, now func() time.Time) *memoryBinder {
	if now == nil {
		now = time.Now
	}
	if assets == nil {
		assets = newMemoryAssets()
	}
	return &memoryBinder{
		users:  users,
		store:  store,
		assets: assets,
		codes:  map[string]storedCode{},
		now:    now,
	}
}

func (b *memoryBinder) Issue(ctx context.Context, userID int64) (BindTicket, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return issueBind(ctx, b, userID, b.now())
}

func (b *memoryBinder) Complete(ctx context.Context, identity Identity, code string, groupID int64) (Account, *service.User, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return applyBind(ctx, b, identity, code, groupID, b.now())
}

func (b *memoryBinder) Status(ctx context.Context, userID int64) (BindStatus, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.BoundStatus(ctx, userID)
}

func (b *memoryBinder) GetUser(ctx context.Context, id int64) (*service.User, error) {
	user, err := b.users.GetByID(ctx, id)
	if err != nil {
		return nil, errBindUserNotFound
	}
	return user, nil
}

func (b *memoryBinder) FindTelegram(ctx context.Context, telegramUserID int64) (*Account, error) {
	return b.store.FindByTelegramUserID(ctx, telegramUserID)
}

func (b *memoryBinder) FindByWebsiteUser(ctx context.Context, userID int64) (*Account, error) {
	return b.store.FindByUserID(ctx, userID)
}

func (b *memoryBinder) InsertTelegram(ctx context.Context, account Account) error {
	return b.store.Insert(ctx, account)
}

func (b *memoryBinder) UpdateTelegramProfile(ctx context.Context, telegramUserID int64, username, displayName string) error {
	return b.store.UpdateProfile(ctx, telegramUserID, username, displayName)
}

func (b *memoryBinder) GrantGroup(ctx context.Context, userID, groupID int64) error {
	if groupID <= 0 {
		return nil
	}
	return b.users.GrantGroup(ctx, userID, groupID)
}

func (b *memoryBinder) AbsorbNative(ctx context.Context, sourceID, targetID, telegramUserID, groupID int64, username, displayName string) error {
	source, err := b.users.GetByID(ctx, sourceID)
	if err != nil || source == nil || !isTelegramNative(source) || sourceID == targetID {
		return errBindConflict
	}
	if err := b.users.AddBalanceFrom(ctx, sourceID, targetID); err != nil {
		return err
	}
	if err := b.users.CopyGroups(ctx, sourceID, targetID, groupID); err != nil {
		return err
	}
	b.assets.move(sourceID, targetID)
	if err := b.store.ReassignUser(ctx, telegramUserID, targetID, username, displayName); err != nil {
		return err
	}
	return b.users.DeleteUser(ctx, sourceID)
}

func (b *memoryBinder) LookupCode(_ context.Context, codeHash string, now time.Time) (int64, error) {
	row, ok := b.codes[codeHash]
	if !ok || row.Consumed || !row.ExpiresAt.After(now) {
		return 0, errBindInvalid
	}
	return row.UserID, nil
}

func (b *memoryBinder) ConsumeCode(_ context.Context, codeHash string, now time.Time) error {
	row, ok := b.codes[codeHash]
	if !ok || row.Consumed || !row.ExpiresAt.After(now) {
		return errBindInvalid
	}
	row.Consumed = true
	b.codes[codeHash] = row
	return nil
}

func (b *memoryBinder) SaveCode(_ context.Context, userID int64, codeHash string, expires time.Time) error {
	for hash, row := range b.codes {
		if row.UserID == userID {
			delete(b.codes, hash)
		}
	}
	b.codes[codeHash] = storedCode{UserID: userID, ExpiresAt: expires}
	return nil
}

func (b *memoryBinder) BoundStatus(ctx context.Context, userID int64) (BindStatus, error) {
	account, err := b.store.FindByUserID(ctx, userID)
	if errors.Is(err, errAccountNotFound) {
		return BindStatus{}, nil
	}
	if err != nil {
		return BindStatus{}, err
	}
	return BindStatus{Bound: true, TelegramUserID: account.TelegramUserID, TelegramUsername: account.Username}, nil
}
