package service

import (
	"encoding/json"
	"math"
	"sort"
	"time"
)

// UtilizationPoint 是 5h 窗口利用率的一个采样点（util 为 0-1 小数）。
type UtilizationPoint struct {
	At   time.Time
	Util float64
}

// PassiveUsage5hHistoryExtraKey 是账号 Extra 中利用率采样历史的键。
// 值为 [[unix秒, util], ...] 数组，节流追加、上限截断，见
// AppendUtilizationHistory。调度投影须包含此键与 passive_usage_sampled_at。
const PassiveUsage5hHistoryExtraKey = "passive_usage_5h_history"

const (
	utilizationHistoryMaxPoints    = 60
	utilizationHistoryMinGapSecond = 60
	utilizationHistoryMinDelta     = 0.01
)

// ParseUtilizationHistory 从 Extra 原始值解析采样历史，兼容 JSON 反序列化
// 的 []any{[]any{float64,float64}} 与内存中的 []UtilizationPoint。
func ParseUtilizationHistory(raw any) []UtilizationPoint {
	switch v := raw.(type) {
	case []UtilizationPoint:
		out := make([]UtilizationPoint, len(v))
		copy(out, v)
		return out
	case []any:
		out := make([]UtilizationPoint, 0, len(v))
		for _, item := range v {
			pair, ok := item.([]any)
			if !ok || len(pair) != 2 {
				continue
			}
			ts, ok1 := toFloat64(pair[0])
			util, ok2 := toFloat64(pair[1])
			if !ok1 || !ok2 || ts <= 0 {
				continue
			}
			out = append(out, UtilizationPoint{At: time.Unix(int64(ts), 0), Util: util})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
		return out
	default:
		return nil
	}
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

// AppendUtilizationHistory 节流追加采样点并返回可写入 Extra 的原始值。
// 距上一点不足 60s 且利用率变化不足 0.01 时不追加（防热路径写放大）；
// 超过上限丢弃最旧点。返回 nil 表示无需写入。
func AppendUtilizationHistory(existing []UtilizationPoint, at time.Time, util float64) []any {
	if util < 0 || math.IsNaN(util) || math.IsInf(util, 0) {
		return nil
	}
	if n := len(existing); n > 0 {
		last := existing[n-1]
		if at.Sub(last.At) < utilizationHistoryMinGapSecond*time.Second &&
			math.Abs(util-last.Util) < utilizationHistoryMinDelta {
			return nil
		}
		if !at.After(last.At) {
			return nil
		}
	}
	points := append(append([]UtilizationPoint{}, existing...), UtilizationPoint{At: at, Util: util})
	if len(points) > utilizationHistoryMaxPoints {
		points = points[len(points)-utilizationHistoryMaxPoints:]
	}
	out := make([]any, 0, len(points))
	for _, p := range points {
		out = append(out, []any{p.At.Unix(), p.Util})
	}
	return out
}

// UtilizationBurnRate 从采样历史估算利用率增速（util/秒）。
// 跨度不足 2 分钟或非递增时返回 0（不可用）。
func UtilizationBurnRate(history []UtilizationPoint) float64 {
	if len(history) < 2 {
		return 0
	}
	first, last := history[0], history[len(history)-1]
	span := last.At.Sub(first.At).Seconds()
	if span < 120 {
		return 0
	}
	rate := (last.Util - first.Util) / span
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return 0
	}
	return rate
}

// FunnelCooldownInput 是漏斗冷却纯函数的输入。
type FunnelCooldownInput struct {
	// Utilization 最新 5h 利用率（0-1）；负数表示未知。
	Utilization float64
	SampledAt   time.Time
	// WindowResetAt 5h 窗口重置时刻，可为 nil。
	WindowResetAt *time.Time
	History       []UtilizationPoint
	// ThresholdPercent 平台停调阈值（百分数，如 78）；>=100 或 <=0 视为
	// 未配置，安全线按 100×SafetyRatio 计算。
	ThresholdPercent int
	SafetyRatio      float64
	MinCooldown      time.Duration
	MaxCooldown      time.Duration
	Now              time.Time
	// JitterSeed 确定性抖动种子（通常用 accountID），避免全池同刻解冻。
	JitterSeed int64
}

// FunnelCooldownReason 标识冷却结论来源，供日志与结构化区分。
type FunnelCooldownReason string

const (
	FunnelReasonBelowSafety FunnelCooldownReason = "below_safety_line"
	FunnelReasonAboveSafety FunnelCooldownReason = "above_safety_line"
	FunnelReasonUnknownUtil FunnelCooldownReason = "unknown_utilization"
	FunnelReasonStaleSample FunnelCooldownReason = "stale_sample"
)

// ComputeFunnelCooldownDeadline 计算新持有者最早可 claim 的时刻。
//
// 模型：账号 5h 窗口额度是漏斗，客户消耗是流入、窗口滑动是流出。
// 释放后无新流入，利用率按窗口滑动线性回落（重置时刻归零）；
// 安全线 = 停调阈值 × SafetyRatio。利用率高于安全线时，冷却时长为
// 超出部分按流出速率回落到安全线所需时间，夹在 [Min, Max] 内并加
// 确定性抖动。截止时刻锚定采样时刻而非 Now，保证重复求值不后推
// （时间函数释放条件），且不晚于窗口重置时刻。
func ComputeFunnelCooldownDeadline(in FunnelCooldownInput) (time.Time, FunnelCooldownReason) {
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	minCD := in.MinCooldown
	if minCD < 0 {
		minCD = 0
	}
	maxCD := in.MaxCooldown
	if maxCD < minCD {
		maxCD = minCD
	}
	ratio := in.SafetyRatio
	if ratio <= 0 || ratio > 1 || math.IsNaN(ratio) {
		ratio = 0.85
	}
	threshold := float64(in.ThresholdPercent) / 100
	if threshold <= 0 || threshold > 1 {
		threshold = 1
	}
	safety := threshold * ratio

	anchor := in.SampledAt
	if anchor.IsZero() || in.Utilization < 0 || math.IsNaN(in.Utilization) {
		// 无利用率数据：只靠锁内最小间隔（MinGap）保护，不额外冷却。
		return now, FunnelReasonUnknownUtil
	}
	if now.Sub(anchor) > 30*time.Minute {
		// 采样过期：窗口已滑动，利用率大概率回落；锚定采样时刻的
		// 最小冷却通常已过，不阻塞新 claim。
		return anchor.Add(minCD), FunnelReasonStaleSample
	}
	if in.Utilization <= safety {
		return anchor.Add(minCD), FunnelReasonBelowSafety
	}

	excess := in.Utilization - safety
	// 流出速率：优先窗口滑动速率（util 在重置时刻归零），
	// 其次历史增速的倒数关系不可用时用 5h 全窗口平均速率兜底。
	drainRate := 0.0
	if in.WindowResetAt != nil && in.WindowResetAt.After(anchor) {
		drainRate = in.Utilization / in.WindowResetAt.Sub(anchor).Seconds()
	}
	if drainRate <= 0 {
		if burn := UtilizationBurnRate(in.History); burn > 0 {
			// 增速越快说明刚才消耗越猛，冷却按超出量/增速放大，
			// 但流出不可能快于窗口滑动，取两者较慢者更保守：
			// 这里 burn 仅作无重置信息时的量级估计。
			drainRate = burn
		}
	}
	if drainRate <= 0 {
		drainRate = 1.0 / (5 * 3600)
	}
	cooldown := time.Duration(excess / drainRate * float64(time.Second))
	if cooldown < minCD {
		cooldown = minCD
	}
	if cooldown > maxCD {
		cooldown = maxCD
	}
	// 确定性抖动：+0–10%，同账号同采样结果稳定。
	if in.JitterSeed != 0 && cooldown > 0 {
		jitterPct := float64((in.JitterSeed*2654435761)%100) / 1000 // 0–0.099
		if jitterPct < 0 {
			jitterPct = -jitterPct
		}
		cooldown += time.Duration(float64(cooldown) * jitterPct)
	}
	deadline := anchor.Add(cooldown)
	if in.WindowResetAt != nil && deadline.After(*in.WindowResetAt) {
		deadline = *in.WindowResetAt
	}
	if cap := now.Add(maxCD); deadline.After(cap) {
		deadline = cap
	}
	return deadline, FunnelReasonAboveSafety
}
