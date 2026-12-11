package repository

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

// migration 263 文本守卫：专属字段幂等加列、并发 rollup 表、auth 缓存
// 失效触发器必须包含全部专属字段（漏一个，后台改值后热路径读旧快照）。
func TestMigration263ExclusiveScheduling(t *testing.T) {
	raw, err := fs.ReadFile(migrations.FS, "263_group_exclusive_scheduling.sql")
	require.NoError(t, err)
	sql := string(raw)

	for _, col := range []string{
		"exclusive_scheduling_enabled",
		"exclusive_idle_release_minutes",
		"exclusive_preempt_idle_minutes",
		"exclusive_cooldown_min_seconds",
		"exclusive_cooldown_max_seconds",
		"exclusive_safety_ratio",
		"exclusive_lock_max_concurrency",
	} {
		require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS "+col, "加列必须幂等: %s", col)
		require.Contains(t, sql, "OLD."+col+" IS NOT DISTINCT FROM NEW."+col,
			"触发器必须比较 %s", col)
	}
	require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS account_concurrency_rollup")
	require.Contains(t, sql, "enqueue_group_auth_cache_invalidation")
	// 触发器基线字段（193）不得在扩展时丢失。
	for _, col := range []string{"profit_control_enabled", "peak_rate_enabled", "rate_multiplier", "is_exclusive"} {
		require.True(t, strings.Contains(sql, "OLD."+col), "触发器基线字段丢失: %s", col)
	}
}
