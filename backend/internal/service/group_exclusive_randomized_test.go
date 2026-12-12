package service

import "testing"

// 随机区间取值：同账号稳定、落在区间内、不同账号有散布。
func TestExclusiveRandomizedAccountValues(t *testing.T) {
	cfg := DefaultExclusiveSchedulingConfig()
	seen := map[int]bool{}
	for id := int64(1); id <= 200; id++ {
		v := cfg.AccountLockConcurrency(id)
		if v < 4 || v > 8 {
			t.Fatalf("account %d lock concurrency %d out of [4,8]", id, v)
		}
		if again := cfg.AccountLockConcurrency(id); again != v {
			t.Fatalf("account %d not stable: %d != %d", id, v, again)
		}
		seen[v] = true
		idle := cfg.AccountIdleReleaseMinutes(id)
		if idle < 8 || idle > 16 {
			t.Fatalf("account %d idle %d out of [8,16]", id, idle)
		}
		rpm := cfg.AccountRPM(id)
		if rpm < 10 || rpm > 20 {
			t.Fatalf("account %d rpm %d out of [10,20]", id, rpm)
		}
	}
	if len(seen) < 4 {
		t.Fatalf("lock concurrency not spread across accounts: %v", seen)
	}
}

// 未配区间（两端 0）回退固定值；RPM 返回 0 表示回退账号 base_rpm。
func TestExclusiveRandomizedFallback(t *testing.T) {
	cfg := ExclusiveSchedulingConfig{
		IdleReleaseMinutes: 12,
		LockMaxConcurrency: 6,
	}.Effective()
	if got := cfg.AccountLockConcurrency(42); got != 6 {
		t.Fatalf("lock concurrency fallback = %d, want 6", got)
	}
	if got := cfg.AccountIdleReleaseMinutes(42); got != 12 {
		t.Fatalf("idle fallback = %d, want 12", got)
	}
	if got := cfg.AccountRPM(42); got != 0 {
		t.Fatalf("rpm fallback = %d, want 0", got)
	}
}

// 非法区间在 Effective 中清零回退；校验层拒绝非法区间。
func TestExclusiveRandomizedInvalidRange(t *testing.T) {
	cfg := ExclusiveSchedulingConfig{
		Enabled:            true,
		IdleReleaseMinutes: 12,
		PreemptIdleMinutes: 3,
		CooldownMinSeconds: 60,
		CooldownMaxSeconds: 3600,
		SafetyRatio:        0.85,
		LockMaxConcurrency: 6,
		LockConcurrencyMin: 9,
		LockConcurrencyMax: 4, // min>max
		RPMMin:             0,
		RPMMax:             20, // 单端为 0
	}
	eff := cfg.Effective()
	if eff.LockConcurrencyMin != 0 || eff.RPMMax != 0 {
		t.Fatalf("invalid ranges not cleared: %+v", eff)
	}
	if got := eff.AccountLockConcurrency(7); got != 6 {
		t.Fatalf("invalid range should fall back to fixed 6, got %d", got)
	}
	if err := ValidateExclusiveSchedulingConfig(PlatformAnthropic, cfg); err == nil {
		t.Fatal("validate should reject min>max range")
	}
	// 合法区间通过；抢占超过空闲区间下限被拒。
	cfg.LockConcurrencyMin, cfg.LockConcurrencyMax = 4, 8
	cfg.RPMMin, cfg.RPMMax = 10, 20
	cfg.IdleReleaseMinMinutes, cfg.IdleReleaseMaxMinutes = 8, 16
	if err := ValidateExclusiveSchedulingConfig(PlatformAnthropic, cfg); err != nil {
		t.Fatalf("valid ranges rejected: %v", err)
	}
	cfg.PreemptIdleMinutes = 9
	if err := ValidateExclusiveSchedulingConfig(PlatformAnthropic, cfg); err == nil {
		t.Fatal("validate should reject preempt > idle range min")
	}
}

// 边界：min==max 时恒定取该值。
func TestExclusiveRandomizedSingleValueRange(t *testing.T) {
	cfg := ExclusiveSchedulingConfig{LockConcurrencyMin: 6, LockConcurrencyMax: 6}
	for id := int64(1); id <= 20; id++ {
		if got := cfg.AccountLockConcurrency(id); got != 6 {
			t.Fatalf("account %d = %d, want 6", id, got)
		}
	}
}
