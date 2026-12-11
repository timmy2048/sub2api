//go:build unit

package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

// fakeExclusiveLockCache 是 ExclusiveLockCache 的内存实现，语义对齐
// repository 的 Lua claim（同 owner 续用/并发上限/冷却/空闲接管/抢占）。
type fakeExclusiveLockCache struct {
	mu       sync.Mutex
	locks    map[int64]*ExclusiveLockState
	inflight map[int64]map[string]bool
	affinity map[string]int64
	failErr  error
}

func newFakeExclusiveLockCache() *fakeExclusiveLockCache {
	return &fakeExclusiveLockCache{
		locks:    make(map[int64]*ExclusiveLockState),
		inflight: make(map[int64]map[string]bool),
		affinity: make(map[string]int64),
	}
}

func (f *fakeExclusiveLockCache) Claim(_ context.Context, req ExclusiveClaimRequest) (ExclusiveClaimCode, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failErr != nil {
		return ExclusiveClaimBusy, f.failErr
	}
	now := time.Now()
	lock := f.locks[req.AccountID]
	inflight := len(f.inflight[req.AccountID])
	acquire := func(code ExclusiveClaimCode) ExclusiveClaimCode {
		if f.inflight[req.AccountID] == nil {
			f.inflight[req.AccountID] = make(map[string]bool)
		}
		f.inflight[req.AccountID][req.RequestID] = true
		f.locks[req.AccountID] = &ExclusiveLockState{
			Owner: req.Owner, SessionKey: req.SessionKey,
			LastActiveAt: now, Inflight: len(f.inflight[req.AccountID]),
		}
		return code
	}
	if lock != nil && lock.Owner == req.Owner {
		if req.MaxInflight > 0 && inflight >= req.MaxInflight {
			return ExclusiveClaimInflightFull, nil
		}
		return acquire(ExclusiveClaimContinued), nil
	}
	if now.Before(req.NotBefore) {
		return ExclusiveClaimCooldown, nil
	}
	if lock != nil && req.MinGapSeconds > 0 && inflight == 0 &&
		now.Sub(lock.LastActiveAt) < time.Duration(req.MinGapSeconds)*time.Second {
		return ExclusiveClaimCooldown, nil
	}
	if lock == nil {
		if inflight > 0 {
			return ExclusiveClaimBusy, nil
		}
		return acquire(ExclusiveClaimAcquired), nil
	}
	if inflight > 0 {
		return ExclusiveClaimBusy, nil
	}
	idle := now.Sub(lock.LastActiveAt)
	if idle >= req.IdleRelease || (req.AllowPreempt && idle >= req.PreemptIdle) {
		return acquire(ExclusiveClaimAcquired), nil
	}
	return ExclusiveClaimBusy, nil
}

func (f *fakeExclusiveLockCache) Release(_ context.Context, accountID int64, owner, requestID string, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.inflight[accountID], requestID)
	if lock := f.locks[accountID]; lock != nil && lock.Owner == owner {
		lock.LastActiveAt = time.Now()
		lock.Inflight = len(f.inflight[accountID])
	}
	return nil
}

func (f *fakeExclusiveLockCache) GetLockStates(_ context.Context, ids []int64) (map[int64]*ExclusiveLockState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failErr != nil {
		return nil, f.failErr
	}
	out := make(map[int64]*ExclusiveLockState)
	for _, id := range ids {
		if lock := f.locks[id]; lock != nil {
			cp := *lock
			cp.Inflight = len(f.inflight[id])
			out[id] = &cp
		}
	}
	return out, nil
}

func (f *fakeExclusiveLockCache) GetAffinity(_ context.Context, groupID int64, owner, sessionKey string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.affinity[fmt.Sprintf("%d:%s:%s", groupID, owner, sessionKey)], nil
}

func (f *fakeExclusiveLockCache) SetAffinity(_ context.Context, groupID int64, owner, sessionKey string, accountID int64, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.affinity[fmt.Sprintf("%d:%s:%s", groupID, owner, sessionKey)] = accountID
	return nil
}

type fakeExclusiveAccountRepo struct {
	AccountRepository
	accounts []Account
}

func (r *fakeExclusiveAccountRepo) ListSchedulableByGroupIDAndPlatforms(_ context.Context, _ int64, _ []string) ([]Account, error) {
	return append([]Account(nil), r.accounts...), nil
}

func exclusiveTestGroup() *Group {
	return &Group{
		ID: 9, Platform: PlatformAnthropic, Status: StatusActive,
		ExclusiveSchedulingEnabled:  true,
		ExclusiveIdleReleaseMinutes: 12,
		ExclusivePreemptIdleMinutes: 3,
		ExclusiveCooldownMinSeconds: 1,
		ExclusiveCooldownMaxSeconds: 3600,
		ExclusiveSafetyRatio:        0.85,
		ExclusiveLockMaxConcurrency: 5,
	}
}

func exclusiveTestAccount(id int64) Account {
	return Account{
		ID: id, Platform: PlatformAnthropic, Type: AccountTypeAPIKey,
		Status: StatusActive, Schedulable: true, Concurrency: 10, Priority: 1,
		Extra: map[string]any{},
	}
}

func exclusiveTestService(cache *fakeExclusiveLockCache, accounts ...Account) *GatewayService {
	return &GatewayService{
		accountRepo:        &fakeExclusiveAccountRepo{accounts: accounts},
		exclusiveLockCache: cache,
	}
}

func exclusiveCtx(userID, apiKeyID int64) context.Context {
	ctx := context.WithValue(context.Background(), ctxkey.UserID, userID)
	return context.WithValue(ctx, ctxkey.APIKeyID, apiKeyID)
}

func TestExclusiveSelectAffinityAndOwnerIsolation(t *testing.T) {
	cache := newFakeExclusiveLockCache()
	svc := exclusiveTestService(cache, exclusiveTestAccount(1), exclusiveTestAccount(2))
	group := exclusiveTestGroup()
	gid := group.ID

	// 客户 A 选号并持有（不释放，模拟在途）。
	resA, err := svc.selectAccountExclusive(exclusiveCtx(100, 1), group, &gid, "", "", nil, "", 100)
	require.NoError(t, err)
	require.Nil(t, resA.WaitPlan, "专属模式不发 WaitPlan")

	// 客户 B 不能拿到 A 锁定的账号，只能换另一号（换号不排队）。
	resB, err := svc.selectAccountExclusive(exclusiveCtx(200, 2), group, &gid, "", "", nil, "", 200)
	require.NoError(t, err)
	require.NotEqual(t, resA.Account.ID, resB.Account.ID)

	// A 再次请求续用亲和账号。
	resA2, err := svc.selectAccountExclusive(exclusiveCtx(100, 1), group, &gid, "", "", nil, "", 100)
	require.NoError(t, err)
	require.Equal(t, resA.Account.ID, resA2.Account.ID)

	resA.ReleaseFunc()
	resA2.ReleaseFunc()
	resB.ReleaseFunc()
}

func TestExclusiveSelectAllLockedBusy(t *testing.T) {
	cache := newFakeExclusiveLockCache()
	svc := exclusiveTestService(cache, exclusiveTestAccount(1))
	group := exclusiveTestGroup()
	gid := group.ID

	resA, err := svc.selectAccountExclusive(exclusiveCtx(100, 1), group, &gid, "", "", nil, "", 100)
	require.NoError(t, err)
	defer resA.ReleaseFunc()

	_, err = svc.selectAccountExclusive(exclusiveCtx(200, 2), group, &gid, "", "", nil, "", 200)
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrExclusiveBusy))
	var busy *ExclusiveBusyError
	require.ErrorAs(t, err, &busy)
	require.Equal(t, "all_accounts_locked", busy.Reason)
	require.GreaterOrEqual(t, busy.RetryAfter, 5*time.Second)
	require.LessOrEqual(t, busy.RetryAfter, 60*time.Second)
}

func TestExclusiveSelectPreemptIdleLock(t *testing.T) {
	cache := newFakeExclusiveLockCache()
	// 他人锁空闲 5 分钟（>抢占 3 分钟、<释放 12 分钟）、无在途。
	cache.locks[1] = &ExclusiveLockState{Owner: "u999:k9", LastActiveAt: time.Now().Add(-5 * time.Minute)}
	svc := exclusiveTestService(cache, exclusiveTestAccount(1))
	group := exclusiveTestGroup()
	gid := group.ID

	res, err := svc.selectAccountExclusive(exclusiveCtx(100, 1), group, &gid, "", "", nil, "", 100)
	require.NoError(t, err, "满载时应抢占空闲超阈值的锁")
	require.Equal(t, int64(1), res.Account.ID)
	res.ReleaseFunc()
}

func TestExclusiveSelectFailClosed(t *testing.T) {
	group := exclusiveTestGroup()
	gid := group.ID

	// 无客户身份 fail-closed。
	cache := newFakeExclusiveLockCache()
	svc := exclusiveTestService(cache, exclusiveTestAccount(1))
	_, err := svc.selectAccountExclusive(context.Background(), group, &gid, "", "", nil, "", 0)
	require.True(t, errors.Is(err, ErrExclusiveBusy))

	// 锁存储故障 fail-closed，不放行共享。
	cache.failErr = errors.New("redis down")
	_, err = svc.selectAccountExclusive(exclusiveCtx(100, 1), group, &gid, "", "", nil, "", 100)
	require.True(t, errors.Is(err, ErrExclusiveBusy))
	var busy *ExclusiveBusyError
	require.ErrorAs(t, err, &busy)
	require.Equal(t, "lock_store_unavailable", busy.Reason)

	// 锁缓存未注入 fail-closed。
	svc2 := &GatewayService{accountRepo: &fakeExclusiveAccountRepo{accounts: []Account{exclusiveTestAccount(1)}}}
	_, err = svc2.selectAccountExclusive(exclusiveCtx(100, 1), group, &gid, "", "", nil, "", 100)
	require.True(t, errors.Is(err, ErrExclusiveBusy))
}

func TestExclusiveSelectInflightFull(t *testing.T) {
	cache := newFakeExclusiveLockCache()
	svc := exclusiveTestService(cache, exclusiveTestAccount(1))
	group := exclusiveTestGroup()
	group.ExclusiveLockMaxConcurrency = 1
	gid := group.ID

	res, err := svc.selectAccountExclusive(exclusiveCtx(100, 1), group, &gid, "", "", nil, "", 100)
	require.NoError(t, err)
	defer res.ReleaseFunc()

	// 同客户第二并发超锁内上限且无其他账号 → 忙碌而非共享。
	_, err = svc.selectAccountExclusive(exclusiveCtx(100, 1), group, &gid, "", "", nil, "", 100)
	require.True(t, errors.Is(err, ErrExclusiveBusy))
}
