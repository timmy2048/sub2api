package dto

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// 专属调度参数是内部运营配置，用户侧只见价格（rate_multiplier），
// 不得出现在普通用户 DTO 中；管理员 DTO 必须完整携带。
var exclusiveJSONFields = []string{
	"exclusive_scheduling_enabled",
	"exclusive_idle_release_minutes",
	"exclusive_preempt_idle_minutes",
	"exclusive_cooldown_min_seconds",
	"exclusive_cooldown_max_seconds",
	"exclusive_safety_ratio",
	"exclusive_lock_max_concurrency",
}

func exclusiveServiceGroup() *service.Group {
	return &service.Group{
		ID:                          8,
		Name:                        "exclusive",
		Platform:                    service.PlatformAnthropic,
		RateMultiplier:              1.5,
		Status:                      service.StatusActive,
		ExclusiveSchedulingEnabled:  true,
		ExclusiveIdleReleaseMinutes: 12,
		ExclusivePreemptIdleMinutes: 3,
		ExclusiveCooldownMinSeconds: 60,
		ExclusiveCooldownMaxSeconds: 3600,
		ExclusiveSafetyRatio:        0.85,
		ExclusiveLockMaxConcurrency: 5,
	}
}

func TestGroupFromServiceOmitsExclusiveScheduling(t *testing.T) {
	for name, got := range map[string]any{
		"GroupFromService":        GroupFromService(exclusiveServiceGroup()),
		"GroupFromServiceShallow": GroupFromServiceShallow(exclusiveServiceGroup()),
	} {
		fields := marshalToMap(t, got)
		for _, f := range exclusiveJSONFields {
			if _, ok := fields[f]; ok {
				t.Errorf("%s: 普通用户 DTO 不得包含 %q", name, f)
			}
		}
		if _, ok := fields["rate_multiplier"]; !ok {
			t.Errorf("%s: 应仍返回 rate_multiplier（用户只见价格）", name)
		}
	}
}

func TestGroupFromServiceAdminIncludesExclusiveScheduling(t *testing.T) {
	fields := marshalToMap(t, GroupFromServiceAdmin(exclusiveServiceGroup()))
	for _, f := range exclusiveJSONFields {
		if _, ok := fields[f]; !ok {
			t.Errorf("管理员 DTO 必须包含 %q", f)
		}
	}
}
