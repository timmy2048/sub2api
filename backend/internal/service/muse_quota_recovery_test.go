package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

func TestApplyMuseQuotaSnapshotStoresExtraQuota(t *testing.T) {
	now := time.Date(2026, 6, 3, 12, 0, 0, 0, time.UTC)
	extra := map[string]any{}
	ApplyMuseQuotaSnapshot(extra, map[string]any{
		"plan":            "Free plan",
		"weekly_reset":    "Sep 30",
		"weekly_used_pct": 100,
		"extra_left":      "2B tokens left",
		"extra_used_pct":  12,
		"extra_expires":   "never",
		"found":           true,
	}, now)

	require.Equal(t, 100, extra[museExtraWeeklyUsed])
	require.Equal(t, 12, extra[museExtraExtraUsed])
	require.Equal(t, "2B tokens left", extra[museExtraExtraLeft])
	require.Equal(t, "never", extra[museExtraExtraExpires])
	require.Equal(t, MuseWeeklyResetTime("Sep 30", now).Format(time.RFC3339), extra[museExtraWeeklyResetAt])
	quota := extra[museExtraQuota].(map[string]any)
	require.Equal(t, true, quota["found"])

	cleared := map[string]any{}
	ApplyMuseQuotaSnapshot(cleared, map[string]any{"weekly_used_pct": 10, "weekly_reset": "Sep 30"}, now)
	require.Nil(t, cleared[museExtraExtraUsed])
	require.Nil(t, cleared[museExtraExtraLeft])
	require.Nil(t, cleared[museExtraExtraExpires])
}

func TestEvaluateAccountSchedulingThreshold_MetaWeeklyAndExtraQuota(t *testing.T) {
	now := time.Date(2026, 6, 3, 12, 0, 0, 0, time.UTC)
	reset := MuseWeeklyResetTime("Sep 30", now)

	cases := []struct {
		name   string
		quota  map[string]any
		thresh int
		pause  bool
	}{
		{
			name:   "weekly full but permanent quota remains",
			quota:  map[string]any{"weekly_used_pct": 100, "weekly_reset": "Sep 30", "extra_left": "2B tokens left", "extra_used_pct": 12, "extra_expires": "never", "found": true},
			thresh: 95,
			pause:  false,
		},
		{
			name:   "weekly full and extra percent below same threshold",
			quota:  map[string]any{"weekly_used_pct": 100, "weekly_reset": "Sep 30", "extra_used_pct": 94, "extra_left": "1B tokens left"},
			thresh: 95,
			pause:  false,
		},
		{
			name:   "weekly full and only a non-zero extra_left",
			quota:  map[string]any{"weekly_used_pct": 100, "weekly_reset": "Sep 30", "extra_left": "2B tokens left"},
			thresh: 95,
			pause:  false,
		},
		{
			name:   "weekly full and no permanent quota",
			quota:  map[string]any{"weekly_used_pct": 100, "weekly_reset": "Sep 30", "found": true},
			thresh: 95,
			pause:  true,
		},
		{
			name:   "weekly full and empty extra_left",
			quota:  map[string]any{"weekly_used_pct": 100, "weekly_reset": "Sep 30", "extra_left": ""},
			thresh: 95,
			pause:  true,
		},
		{
			name:   "weekly full and zero extra_left without percent",
			quota:  map[string]any{"weekly_used_pct": 96, "weekly_reset": "Sep 30", "extra_left": "0"},
			thresh: 95,
			pause:  true,
		},
		{
			name:   "weekly full and zero tokens left label",
			quota:  map[string]any{"weekly_used_pct": 100, "weekly_reset": "Sep 30", "extra_left": "0 tokens left"},
			thresh: 95,
			pause:  true,
		},
		{
			name:   "weekly full and extra percent exhausted",
			quota:  map[string]any{"weekly_used_pct": 100, "weekly_reset": "Sep 30", "extra_used_pct": 100, "extra_left": "0 tokens left", "extra_expires": "never"},
			thresh: 95,
			pause:  true,
		},
		{
			name:   "weekly full and extra percent at threshold even if label remains",
			quota:  map[string]any{"weekly_used_pct": 100, "weekly_reset": "Sep 30", "extra_used_pct": 95, "extra_left": "2B tokens left"},
			thresh: 95,
			pause:  true,
		},
		{
			name:   "zero extra_left overrides a low extra percent",
			quota:  map[string]any{"weekly_used_pct": 100, "weekly_reset": "Sep 30", "extra_used_pct": 12, "extra_left": "0 tokens left"},
			thresh: 95,
			pause:  true,
		},
		{
			name:   "weekly recovered while permanent quota stays exhausted",
			quota:  map[string]any{"weekly_used_pct": 8, "weekly_reset": "Sep 30", "extra_used_pct": 100, "extra_left": "0"},
			thresh: 95,
			pause:  false,
		},
		{
			name:   "weekly below threshold with no extra quota",
			quota:  map[string]any{"weekly_used_pct": 40, "weekly_reset": "Sep 30"},
			thresh: 95,
			pause:  false,
		},
		{
			name:   "threshold disabled",
			quota:  map[string]any{"weekly_used_pct": 100, "weekly_reset": "Sep 30", "extra_used_pct": 100, "extra_left": "0"},
			thresh: 100,
			pause:  false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			extra := map[string]any{}
			ApplyMuseQuotaSnapshot(extra, tc.quota, now)
			account := &Account{Platform: PlatformMeta, Type: AccountTypeMuse, Extra: extra}
			decision := EvaluateAccountSchedulingThreshold(account, map[string]int{PlatformMeta: tc.thresh}, now)
			require.Equal(t, tc.pause, decision.ShouldPause)
			if tc.pause {
				require.Equal(t, "weekly", decision.Window)
				require.Equal(t, "muse", decision.Scope)
				require.NotNil(t, decision.Until)
				require.True(t, reset.Equal(decision.Until.UTC()))
			}
		})
	}
}

func TestMuseSchedulingThresholdPausesOnlyWhenBothQuotasAreExhausted(t *testing.T) {
	svc, repo := newMuseThresholdService(t, 95)
	now := time.Now().UTC()

	kept := museThresholdAccount(nil)
	svc.applyRemoteAccount(context.Background(), kept, map[string]any{
		"quota": map[string]any{
			"weekly_used_pct": 100,
			"weekly_reset":    "Sep 30",
			"extra_left":      "2B tokens left",
			"extra_used_pct":  12,
			"extra_expires":   "never",
			"found":           true,
		},
	}, now)
	require.Equal(t, 0, repo.tempCalls)
	require.Nil(t, kept.TempUnschedulableUntil)
	require.False(t, EvaluateAccountSchedulingThreshold(kept, map[string]int{PlatformMeta: 95}, now).ShouldPause)

	paused := museThresholdAccount(nil)
	svc.applyRemoteAccount(context.Background(), paused, map[string]any{
		"quota": map[string]any{"weekly_used_pct": 100, "weekly_reset": "Sep 30"},
	}, now)
	require.Equal(t, 1, repo.tempCalls)
	require.NotNil(t, paused.TempUnschedulableUntil)
	require.True(t, IsAccountSchedulingThresholdReason(paused.TempUnschedulableReason))
	require.True(t, MuseWeeklyResetTime("Sep 30", now).Equal(paused.TempUnschedulableUntil.UTC()))
	require.False(t, paused.IsSchedulable())
}

func TestMuseSchedulingThresholdClearsPauseWhenWeeklyRecovers(t *testing.T) {
	svc, repo := newMuseThresholdService(t, 95)
	now := time.Now().UTC()
	until := now.Add(72 * time.Hour).Truncate(time.Second)
	account := museThresholdAccount(&until)

	recovered := map[string]any{
		"weekly_used_pct": 4,
		"weekly_reset":    "Sep 30",
		"extra_used_pct":  100,
		"extra_left":      "0 tokens left",
		"extra_expires":   "never",
		"found":           true,
	}
	svc.applyRemoteAccount(context.Background(), account, map[string]any{"quota": recovered}, now)

	decision := EvaluateAccountSchedulingThreshold(account, map[string]int{PlatformMeta: 95}, now)
	require.False(t, decision.ShouldPause)
	require.Equal(t, 1, repo.clearCalls)
	require.Nil(t, account.TempUnschedulableUntil)
	require.Empty(t, account.TempUnschedulableReason)
	require.True(t, account.IsSchedulable())

	svc.absorbProbe(context.Background(), account, "quota", recovered)
	require.Equal(t, 1, repo.clearCalls, "a second refresh with no threshold pause does not clear again")
	require.True(t, account.IsSchedulable())
}

func TestMuseSchedulingThresholdClearsPauseWhenExtraQuotaReturns(t *testing.T) {
	svc, repo := newMuseThresholdService(t, 95)
	now := time.Now().UTC()
	until := now.Add(48 * time.Hour).Truncate(time.Second)
	account := museThresholdAccount(&until)

	svc.absorbProbe(context.Background(), account, "quota", map[string]any{
		"weekly_used_pct": 100,
		"weekly_reset":    "Sep 30",
		"extra_left":      "2B tokens left",
		"extra_used_pct":  12,
		"extra_expires":   "never",
	})

	require.False(t, EvaluateAccountSchedulingThreshold(account, map[string]int{PlatformMeta: 95}, now).ShouldPause)
	require.Equal(t, 1, repo.clearCalls)
	require.Nil(t, account.TempUnschedulableUntil)
	require.True(t, account.IsSchedulable())
}

func TestMuseSchedulingThresholdDoesNotClearUnrelatedPauses(t *testing.T) {
	svc, repo := newMuseThresholdService(t, 95)
	now := time.Now().UTC()
	recovered := map[string]any{"quota": map[string]any{
		"weekly_used_pct": 3,
		"weekly_reset":    "Sep 30",
		"extra_used_pct":  100,
		"extra_left":      "0",
	}}

	cases := []struct {
		name        string
		status      string
		schedulable bool
		reason      string
	}{
		{name: "auth failure pause", status: StatusActive, schedulable: true, reason: "OAuth 401: unauthorized"},
		{name: "upstream quota string", status: StatusActive, schedulable: true, reason: "weekly quota exhausted"},
		{name: "manual unschedulable", status: StatusActive, schedulable: false, reason: museThresholdReason(time.Now().UTC().Add(time.Hour))},
		{name: "inactive account", status: StatusError, schedulable: true, reason: museThresholdReason(time.Now().UTC().Add(time.Hour))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			until := now.Add(24 * time.Hour)
			account := museThresholdAccount(&until)
			account.Status = tc.status
			account.Schedulable = tc.schedulable
			account.TempUnschedulableReason = tc.reason
			before := repo.clearCalls
			schedulableCalls := repo.schedulableCalls

			svc.applyRemoteAccount(context.Background(), account, recovered, now)

			require.Equal(t, before, repo.clearCalls)
			require.Equal(t, schedulableCalls, repo.schedulableCalls)
			require.Equal(t, tc.schedulable, account.Schedulable)
			require.Equal(t, tc.status, account.Status)
			require.NotNil(t, account.TempUnschedulableUntil)
			require.Equal(t, tc.reason, account.TempUnschedulableReason)
		})
	}
}

func TestMusePausedAccountBecomesSchedulableAfterResetTime(t *testing.T) {
	past := time.Now().Add(-time.Minute)
	account := museThresholdAccount(&past)
	account.Extra = map[string]any{
		museExtraWeeklyUsed:    100,
		museExtraWeeklyResetAt: past.Format(time.RFC3339),
		museExtraExtraUsed:     100,
		museExtraExtraLeft:     "0",
	}
	require.True(t, account.IsSchedulable())
	require.False(t, EvaluateAccountSchedulingThreshold(account, map[string]int{PlatformMeta: 95}, time.Now().UTC()).ShouldPause)
}

func TestCreateVideoRejectsDurationBeforeAccountOrCharge(t *testing.T) {
	svc := NewMuseMediaService(nil, nil, nil, nil, nil, nil, nil, nil, nil)
	groupID := int64(7)
	apiKey := &APIKey{ID: 1, UserID: 2, GroupID: &groupID, Group: &Group{ID: groupID, Platform: PlatformMeta}}

	rejected := []any{11, 20, 0, -5, "11", "20", "0", "-5", 10.5}
	for _, duration := range rejected {
		_, err := svc.CreateVideo(context.Background(), apiKey, map[string]any{"prompt": "a cat", "duration": duration})
		var invalid *MuseInvalidRequestError
		require.ErrorAs(t, err, &invalid)
		require.Equal(t, "duration must be between 1 and 10 seconds for muse-video", invalid.Error())
	}

	for _, duration := range []any{nil, 5, 10, "5", "10", 10.0} {
		body := map[string]any{"prompt": "a cat"}
		if duration != nil {
			body["duration"] = duration
		}
		_, err := svc.CreateVideo(context.Background(), apiKey, body)
		var invalid *MuseInvalidRequestError
		require.False(t, errorAsInvalid(err, &invalid))
		require.ErrorContains(t, err, "no media account is available")
	}

	seconds, err := museVideoDuration(nil)
	require.NoError(t, err)
	require.Equal(t, 10, seconds)
	seconds, err = museVideoDuration(map[string]any{})
	require.NoError(t, err)
	require.Equal(t, 10, seconds)
	seconds, err = museVideoDuration(map[string]any{"duration": "  "})
	require.NoError(t, err)
	require.Equal(t, 10, seconds)
}

func errorAsInvalid(err error, target **MuseInvalidRequestError) bool {
	if err == nil {
		return false
	}
	invalid, ok := err.(*MuseInvalidRequestError)
	if ok && target != nil {
		*target = invalid
	}
	return ok
}

func newMuseThresholdService(t *testing.T, threshold int) (*MuseAccountService, *museQuotaRepo) {
	t.Helper()
	accountSchedulingThresholdsSF.Forget(SettingKeyAccountSchedulingThresholds)
	accountSchedulingThresholdsCache.Store(&cachedAccountSchedulingThresholds{})
	t.Cleanup(func() {
		accountSchedulingThresholdsSF.Forget(SettingKeyAccountSchedulingThresholds)
		accountSchedulingThresholdsCache.Store(&cachedAccountSchedulingThresholds{})
	})
	settings := &museThresholdSettingRepo{data: map[string]string{
		SettingKeyAccountSchedulingThresholds: fmt.Sprintf(`{"meta":%d}`, threshold),
	}}
	repo := &museQuotaRepo{}
	limiter := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	limiter.SetSettingService(NewSettingService(settings, &config.Config{}))
	return NewMuseAccountService(nil, repo, nil, limiter), repo
}

func museThresholdAccount(until *time.Time) *Account {
	account := &Account{
		ID:          41,
		Platform:    PlatformMeta,
		Type:        AccountTypeMuse,
		Status:      StatusActive,
		Schedulable: true,
		Extra:       map[string]any{},
	}
	if until != nil {
		account.TempUnschedulableUntil = until
		account.TempUnschedulableReason = museThresholdReason(*until)
	}
	return account
}

func museThresholdReason(until time.Time) string {
	return BuildDetailedAccountSchedulingThresholdReason(AccountSchedulingThresholdReasonInput{
		Platform:         PlatformMeta,
		Window:           "weekly",
		Scope:            "muse",
		ThresholdPercent: 95,
		UsedPercent:      100,
		Until:            until,
		Now:              until.Add(-time.Hour),
	})
}

type museThresholdSettingRepo struct {
	data map[string]string
}

func (r *museThresholdSettingRepo) Get(_ context.Context, key string) (*Setting, error) {
	value, ok := r.data[key]
	if !ok {
		return nil, ErrSettingNotFound
	}
	return &Setting{Key: key, Value: value}, nil
}

func (r *museThresholdSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	value, ok := r.data[key]
	if !ok {
		return "", ErrSettingNotFound
	}
	return value, nil
}

func (r *museThresholdSettingRepo) Set(_ context.Context, key, value string) error {
	r.data[key] = value
	return nil
}

func (r *museThresholdSettingRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := map[string]string{}
	for _, key := range keys {
		if value, ok := r.data[key]; ok {
			out[key] = value
		}
	}
	return out, nil
}

func (r *museThresholdSettingRepo) SetMultiple(_ context.Context, settings map[string]string) error {
	for key, value := range settings {
		r.data[key] = value
	}
	return nil
}

func (r *museThresholdSettingRepo) GetAll(_ context.Context) (map[string]string, error) {
	out := map[string]string{}
	for key, value := range r.data {
		out[key] = value
	}
	return out, nil
}

func (r *museThresholdSettingRepo) Delete(_ context.Context, key string) error {
	delete(r.data, key)
	return nil
}

type museQuotaRepo struct {
	tempCalls        int
	clearCalls       int
	schedulableCalls int
	lastTempUntil    time.Time
	lastTempReason   string
}

func (r *museQuotaRepo) Create(context.Context, *Account) error { return nil }
func (r *museQuotaRepo) GetByID(context.Context, int64) (*Account, error) {
	return nil, nil
}
func (r *museQuotaRepo) GetByIDs(context.Context, []int64) ([]*Account, error) { return nil, nil }
func (r *museQuotaRepo) ExistsByID(context.Context, int64) (bool, error)       { return false, nil }
func (r *museQuotaRepo) GetByCRSAccountID(context.Context, string) (*Account, error) {
	return nil, nil
}
func (r *museQuotaRepo) FindByExtraField(context.Context, string, any) ([]Account, error) {
	return nil, nil
}
func (r *museQuotaRepo) ListCRSAccountIDs(context.Context) (map[string]int64, error) {
	return nil, nil
}
func (r *museQuotaRepo) Update(context.Context, *Account) error { return nil }
func (r *museQuotaRepo) Delete(context.Context, int64) error    { return nil }
func (r *museQuotaRepo) List(context.Context, pagination.PaginationParams) ([]Account, *pagination.PaginationResult, error) {
	return nil, nil, nil
}
func (r *museQuotaRepo) ListWithFilters(context.Context, pagination.PaginationParams, string, string, string, string, int64, string) ([]Account, *pagination.PaginationResult, error) {
	return nil, nil, nil
}
func (r *museQuotaRepo) ListAllWithFilters(context.Context, string, string, string, string, int64, string) ([]Account, error) {
	return nil, nil
}
func (r *museQuotaRepo) ListByGroup(context.Context, int64) ([]Account, error) { return nil, nil }
func (r *museQuotaRepo) ListActive(context.Context) ([]Account, error)         { return nil, nil }
func (r *museQuotaRepo) ListByPlatform(context.Context, string) ([]Account, error) {
	return nil, nil
}
func (r *museQuotaRepo) UpdateLastUsed(context.Context, int64) error { return nil }
func (r *museQuotaRepo) BatchUpdateLastUsed(context.Context, map[int64]time.Time) error {
	return nil
}
func (r *museQuotaRepo) SetError(context.Context, int64, string) error { return nil }
func (r *museQuotaRepo) ClearError(context.Context, int64) error       { return nil }
func (r *museQuotaRepo) SetSchedulable(_ context.Context, _ int64, schedulable bool) error {
	r.schedulableCalls++
	_ = schedulable
	return nil
}
func (r *museQuotaRepo) AutoPauseExpiredAccounts(context.Context, time.Time) (int64, error) {
	return 0, nil
}
func (r *museQuotaRepo) BindGroups(context.Context, int64, []int64) error { return nil }
func (r *museQuotaRepo) ListSchedulable(context.Context) ([]Account, error) {
	return nil, nil
}
func (r *museQuotaRepo) ListSchedulableByGroupID(context.Context, int64) ([]Account, error) {
	return nil, nil
}
func (r *museQuotaRepo) ListSchedulableByPlatform(context.Context, string) ([]Account, error) {
	return nil, nil
}
func (r *museQuotaRepo) ListSchedulableByGroupIDAndPlatform(context.Context, int64, string) ([]Account, error) {
	return nil, nil
}
func (r *museQuotaRepo) ListSchedulableByPlatforms(context.Context, []string) ([]Account, error) {
	return nil, nil
}
func (r *museQuotaRepo) ListSchedulableByGroupIDAndPlatforms(context.Context, int64, []string) ([]Account, error) {
	return nil, nil
}
func (r *museQuotaRepo) ListSchedulableUngroupedByPlatform(context.Context, string) ([]Account, error) {
	return nil, nil
}
func (r *museQuotaRepo) ListSchedulableUngroupedByPlatforms(context.Context, []string) ([]Account, error) {
	return nil, nil
}
func (r *museQuotaRepo) ListModelAvailabilityCandidates(context.Context, *int64, []string, bool) ([]Account, error) {
	return nil, nil
}
func (r *museQuotaRepo) SetRateLimited(context.Context, int64, time.Time) error { return nil }
func (r *museQuotaRepo) SetModelRateLimit(context.Context, int64, string, time.Time, ...string) error {
	return nil
}
func (r *museQuotaRepo) SetOverloaded(context.Context, int64, time.Time) error { return nil }
func (r *museQuotaRepo) SetTempUnschedulable(_ context.Context, _ int64, until time.Time, reason string) error {
	r.tempCalls++
	r.lastTempUntil = until
	r.lastTempReason = reason
	return nil
}
func (r *museQuotaRepo) ClearTempUnschedulable(context.Context, int64) error {
	r.clearCalls++
	return nil
}
func (r *museQuotaRepo) ClearRateLimit(context.Context, int64) error { return nil }
func (r *museQuotaRepo) ClearAntigravityQuotaScopes(context.Context, int64) error {
	return nil
}
func (r *museQuotaRepo) ClearModelRateLimits(context.Context, int64) error { return nil }
func (r *museQuotaRepo) ClearModelRateLimit(context.Context, int64, string) error {
	return nil
}
func (r *museQuotaRepo) UpdateSessionWindow(context.Context, int64, *time.Time, *time.Time, string) error {
	return nil
}
func (r *museQuotaRepo) UpdateSessionWindowEnd(context.Context, int64, time.Time) error { return nil }
func (r *museQuotaRepo) UpdateExtra(context.Context, int64, map[string]any) error       { return nil }
func (r *museQuotaRepo) BulkUpdate(context.Context, []int64, AccountBulkUpdate) (int64, error) {
	return 0, nil
}
func (r *museQuotaRepo) IncrementQuotaUsed(context.Context, int64, float64) error { return nil }
func (r *museQuotaRepo) ResetQuotaUsedAndClearRateLimitCooldown(context.Context, int64) error {
	return nil
}
func (r *museQuotaRepo) RevertProxyFallback(context.Context, int64) error { return nil }
func (r *museQuotaRepo) ListShadowsByParent(context.Context, int64) ([]*Account, error) {
	return nil, nil
}
