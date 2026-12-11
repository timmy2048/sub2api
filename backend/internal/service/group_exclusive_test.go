//go:build unit

package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestExclusiveConfigEffectiveDefaults(t *testing.T) {
	cfg := ExclusiveSchedulingConfig{Enabled: true}.Effective()
	require.Equal(t, 12, cfg.IdleReleaseMinutes)
	require.Equal(t, 3, cfg.PreemptIdleMinutes)
	require.Equal(t, 60, cfg.CooldownMinSeconds)
	require.Equal(t, 3600, cfg.CooldownMaxSeconds)
	require.Equal(t, 0.85, cfg.SafetyRatio)
	// LockMaxConcurrency 零值即合法语义（账号并发槽上限），Effective 不回落；
	// 默认 5 由 migration 列默认与后台创建链保证。
	require.Equal(t, 0, cfg.LockMaxConcurrency)

	// LockMaxConcurrency=0 是合法语义（用账号并发槽上限），不回落。
	cfg = ExclusiveSchedulingConfig{LockMaxConcurrency: 0, CooldownMinSeconds: 30, CooldownMaxSeconds: 10}.Effective()
	require.Equal(t, 0, cfg.LockMaxConcurrency)
	require.Equal(t, 30, cfg.CooldownMaxSeconds, "冷却上限小于下限时抬到下限")
}

func TestValidateExclusiveSchedulingConfig(t *testing.T) {
	valid := DefaultExclusiveSchedulingConfig()
	valid.Enabled = true
	require.NoError(t, ValidateExclusiveSchedulingConfig(PlatformAnthropic, valid))
	require.Error(t, ValidateExclusiveSchedulingConfig(PlatformOpenAI, valid), "首期仅 anthropic")

	bad := valid
	bad.IdleReleaseMinutes = 0
	require.Error(t, ValidateExclusiveSchedulingConfig(PlatformAnthropic, bad))
	bad = valid
	bad.PreemptIdleMinutes = bad.IdleReleaseMinutes + 1
	require.Error(t, ValidateExclusiveSchedulingConfig(PlatformAnthropic, bad))
	bad = valid
	bad.SafetyRatio = 1.5
	require.Error(t, ValidateExclusiveSchedulingConfig(PlatformAnthropic, bad))
	bad = valid
	bad.LockMaxConcurrency = 101
	require.Error(t, ValidateExclusiveSchedulingConfig(PlatformAnthropic, bad))

	disabled := DefaultExclusiveSchedulingConfig()
	require.NoError(t, ValidateExclusiveSchedulingConfig(PlatformOpenAI, disabled))
}

func TestNormalizeExclusiveSchedulingConfig(t *testing.T) {
	cfg := DefaultExclusiveSchedulingConfig()
	cfg.Enabled = true
	got := NormalizeExclusiveSchedulingConfig(PlatformOpenAI, cfg)
	require.False(t, got.Enabled, "非 anthropic 强制关闭")

	got = NormalizeExclusiveSchedulingConfig(PlatformAnthropic, cfg)
	require.True(t, got.Enabled)
	require.Equal(t, 12, got.IdleReleaseMinutes)
}

func TestGroupRunsExclusiveScheduling(t *testing.T) {
	require.True(t, (&Group{Platform: PlatformAnthropic, ExclusiveSchedulingEnabled: true}).RunsExclusiveScheduling())
	require.False(t, (&Group{Platform: PlatformOpenAI, ExclusiveSchedulingEnabled: true}).RunsExclusiveScheduling())
	require.False(t, (&Group{Platform: PlatformAnthropic}).RunsExclusiveScheduling())
	var nilGroup *Group
	require.False(t, nilGroup.RunsExclusiveScheduling())
}

func funnelInput(now time.Time) FunnelCooldownInput {
	return FunnelCooldownInput{
		Utilization:      0.5,
		SampledAt:        now,
		ThresholdPercent: 78,
		SafetyRatio:      0.85,
		MinCooldown:      60 * time.Second,
		MaxCooldown:      3600 * time.Second,
		Now:              now,
		JitterSeed:       7,
	}
}

func TestFunnelCooldownBelowSafetyLine(t *testing.T) {
	now := time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC)
	in := funnelInput(now) // 安全线 0.78*0.85=0.663，util 0.5 在线下
	deadline, reason := ComputeFunnelCooldownDeadline(in)
	require.Equal(t, FunnelReasonBelowSafety, reason)
	require.WithinDuration(t, now.Add(60*time.Second), deadline, 10*time.Second)
}

func TestFunnelCooldownAboveSafetyLine(t *testing.T) {
	now := time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC)
	in := funnelInput(now)
	in.Utilization = 0.95
	reset := now.Add(2 * time.Hour)
	in.WindowResetAt = &reset
	deadline, reason := ComputeFunnelCooldownDeadline(in)
	require.Equal(t, FunnelReasonAboveSafety, reason)
	require.True(t, deadline.After(now.Add(60*time.Second)), "超安全线冷却应长于最小冷却")
	require.False(t, deadline.After(now.Add(3600*time.Second+time.Minute)), "冷却不超上限")
	require.False(t, deadline.After(reset), "冷却不晚于窗口重置")
}

func TestFunnelCooldownUnknownAndStale(t *testing.T) {
	now := time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC)
	in := funnelInput(now)
	in.Utilization = -1
	deadline, reason := ComputeFunnelCooldownDeadline(in)
	require.Equal(t, FunnelReasonUnknownUtil, reason)
	require.Equal(t, now, deadline)

	in = funnelInput(now)
	in.SampledAt = now.Add(-time.Hour)
	_, reason = ComputeFunnelCooldownDeadline(in)
	require.Equal(t, FunnelReasonStaleSample, reason)
}

func TestUtilizationHistoryAppendParseBurnRate(t *testing.T) {
	now := time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC)
	stored := AppendUtilizationHistory(nil, now, 0.10)
	require.Len(t, stored, 1)
	hist := ParseUtilizationHistory(stored)
	// 节流：60 秒内且变化 <0.01 不追加，返回 nil 表示不写。
	require.Nil(t, AppendUtilizationHistory(hist, now.Add(30*time.Second), 0.105))
	stored = AppendUtilizationHistory(hist, now.Add(5*time.Minute), 0.40)
	require.Len(t, stored, 2)
	hist = ParseUtilizationHistory(stored)

	rate := UtilizationBurnRate(hist)
	require.InDelta(t, 0.30/300.0, rate, 1e-9)

	// JSON 往返形态 []any{[]any{float64,float64}}。
	raw := []any{[]any{float64(now.Unix()), 0.10}, []any{float64(now.Add(5 * time.Minute).Unix()), 0.40}}
	parsed := ParseUtilizationHistory(raw)
	require.Len(t, parsed, 2)
	require.InDelta(t, 0.40, parsed[1].Util, 1e-9)
	require.Empty(t, ParseUtilizationHistory("garbage"))
}

func TestAccountHealthBreach(t *testing.T) {
	// 小流量不误摘：样本不足且无 auth 尖峰。
	ok, _ := accountHealthBreach(AccountErrorStats{Server5xx: 10, TotalErrors: 10}, 0)
	require.False(t, ok, "总样本 <20 不摘")
	// 5xx 持续 + 高错误率。
	ok, reason := accountHealthBreach(AccountErrorStats{Server5xx: 15, TotalErrors: 18}, 2)
	require.True(t, ok)
	require.Contains(t, reason, "server_5xx_sustained")
	// 错误率低不摘。
	ok, _ = accountHealthBreach(AccountErrorStats{Server5xx: 15, TotalErrors: 15}, 100)
	require.False(t, ok)
	// auth 尖峰独立触发。
	ok, reason = accountHealthBreach(AccountErrorStats{Auth401403: 5, TotalErrors: 5}, 100)
	require.True(t, ok)
	require.Contains(t, reason, "auth_error_spike")
	// 429 不触发健康摘出（内置窗口处理）。
	ok, _ = accountHealthBreach(AccountErrorStats{Rate429: 50, TotalErrors: 50}, 0)
	require.False(t, ok)
}
