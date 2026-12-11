package service

// 专属调度参数认证快照往返：调度分流读认证分组，投影/快照/物化任一环
// 漏字段都会静默退回共享调度（独占击穿且无报错）。本测试钉死 service 半程；
// repository 投影白名单由代码审查 + 集成环境验证。

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAPIKeyAuthSnapshotExclusiveSchedulingRoundtrip(t *testing.T) {
	svc := &APIKeyService{}
	groupID := int64(51)
	apiKey := &APIKey{
		ID:      83,
		UserID:  41,
		GroupID: &groupID,
		Key:     "sk-exclusive-roundtrip",
		Name:    "exclusive-auth-roundtrip",
		Status:  StatusActive,
		User: &User{
			ID:          41,
			Email:       "exclusive@test.local",
			Status:      StatusActive,
			Concurrency: 5,
		},
		Group: &Group{
			ID:                          groupID,
			Name:                        "exclusive-roundtrip",
			Platform:                    PlatformAnthropic,
			Status:                      StatusActive,
			Hydrated:                    true,
			RateMultiplier:              1.5,
			SubscriptionType:            SubscriptionTypeStandard,
			ExclusiveSchedulingEnabled:  true,
			ExclusiveIdleReleaseMinutes: 15,
			ExclusivePreemptIdleMinutes: 4,
			ExclusiveCooldownMinSeconds: 90,
			ExclusiveCooldownMaxSeconds: 1800,
			ExclusiveSafetyRatio:        0.8,
			ExclusiveLockMaxConcurrency: 3,
		},
	}

	snapshot := svc.snapshotFromAPIKey(context.Background(), apiKey)
	require.NotNil(t, snapshot)
	require.Equal(t, apiKeyAuthSnapshotVersion, snapshot.Version)

	payload, err := json.Marshal(&APIKeyAuthCacheEntry{Snapshot: snapshot})
	require.NoError(t, err)
	var restored APIKeyAuthCacheEntry
	require.NoError(t, json.Unmarshal(payload, &restored))

	materialized, used, err := svc.applyAuthCacheEntry(apiKey.Key, &restored)
	require.NoError(t, err)
	require.True(t, used)
	require.NotNil(t, materialized.Group)
	require.True(t, materialized.Group.RunsExclusiveScheduling(),
		"还原后的认证分组必须仍跑专属调度（漏物化时本断言最先失败）")
	cfg := materialized.Group.ExclusiveConfig()
	require.Equal(t, 15, cfg.IdleReleaseMinutes)
	require.Equal(t, 4, cfg.PreemptIdleMinutes)
	require.Equal(t, 90, cfg.CooldownMinSeconds)
	require.Equal(t, 1800, cfg.CooldownMaxSeconds)
	require.InDelta(t, 0.8, cfg.SafetyRatio, 1e-12)
	require.Equal(t, 3, cfg.LockMaxConcurrency)
}
