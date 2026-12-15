package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
)

// ErrExclusiveBusy 表示专属锁定调度下当前无可 claim 的账号（全池被锁、
// 冷却中、锁内并发满或锁存储故障 fail-closed）。handler 应映射为
// 503 + Retry-After 立即返回，不进入 failover 换号重试，避免重试风暴。
// 注意不要 wrap ErrNoAvailableAccounts，以免污染无可用账号的监控口径。
var ErrExclusiveBusy = errors.New("exclusive scheduling: all dedicated accounts are busy")

// ExclusiveBusyError 携带建议重试间隔与结构化原因。
type ExclusiveBusyError struct {
	RetryAfter time.Duration
	Reason     string
}

func (e *ExclusiveBusyError) Error() string {
	return fmt.Sprintf("%s (reason=%s, retry_after=%s)", ErrExclusiveBusy, e.Reason, e.RetryAfter)
}

func (e *ExclusiveBusyError) Is(target error) bool { return target == ErrExclusiveBusy }

const (
	exclusiveAffinityTTL        = 24 * time.Hour
	exclusiveCustomerSessionKey = "customer"
)

// exclusiveIdentity 从调度参数与认证 ctx 解析锁持有者身份。
// owner 必须含客户身份（userID+apiKeyID）：metadata session_id 可伪造/碰撞，
// 不能单独作为锁持有者。无身份时返回空串，调用方 fail-closed。
func exclusiveIdentity(ctx context.Context, sub2apiUserID int64) (owner string, userID, apiKeyID int64) {
	userID = sub2apiUserID
	if userID <= 0 && ctx != nil {
		userID, _ = ctx.Value(ctxkey.UserID).(int64)
	}
	if ctx != nil {
		apiKeyID, _ = ctx.Value(ctxkey.APIKeyID).(int64)
	}
	if userID <= 0 {
		return "", 0, apiKeyID
	}
	return fmt.Sprintf("u%d:k%d", userID, apiKeyID), userID, apiKeyID
}

// exclusiveSessionKey 决定亲和键的会话维度：带稳定 metadata session_id 时
// 按会话亲和；否则（非 Claude Code 客户端 sessionHash 每轮变化）退化为
// 客户级亲和。锁本身始终按客户身份独占，与会话维度无关。
func exclusiveSessionKey(metadataUserID string) string {
	if metadataUserID != "" {
		if uid := ParseMetadataUserID(metadataUserID); uid != nil && uid.SessionID != "" {
			return "s:" + uid.SessionID
		}
	}
	return exclusiveCustomerSessionKey
}

func exclusiveRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("ex-%d", time.Now().UnixNano())
	}
	return "ex-" + hex.EncodeToString(b[:])
}

// exclusiveLockTTL 锁记录保留时长：覆盖空闲释放与冷却上限并留缓冲，
// 使 last_active 在冷却判定窗口内可读。
func exclusiveLockTTL(cfg ExclusiveSchedulingConfig) time.Duration {
	ttl := time.Duration(cfg.IdleReleaseMinutes)*time.Minute +
		time.Duration(cfg.CooldownMaxSeconds)*time.Second + 10*time.Minute
	if ttl < 30*time.Minute {
		ttl = 30 * time.Minute
	}
	return ttl
}

// exclusiveFunnelNotBefore 计算账号对新持有者的漏斗冷却截止时刻。
func (s *GatewayService) exclusiveFunnelNotBefore(ctx context.Context, account *Account, cfg ExclusiveSchedulingConfig, now time.Time) time.Time {
	util := -1.0
	if v, ok := account.Extra["session_window_utilization"]; ok {
		if f, ok := toFloat64(v); ok {
			util = f
		}
	}
	var sampledAt time.Time
	if raw, ok := account.Extra["passive_usage_sampled_at"].(string); ok && raw != "" {
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			sampledAt = t
		}
	}
	threshold := 0
	if s.settingService != nil {
		threshold = s.settingService.GetAccountSchedulingThresholds(ctx)[PlatformAnthropic]
	}
	deadline, _ := ComputeFunnelCooldownDeadline(FunnelCooldownInput{
		Utilization:      util,
		SampledAt:        sampledAt,
		WindowResetAt:    account.SessionWindowEnd,
		History:          ParseUtilizationHistory(account.Extra[PassiveUsage5hHistoryExtraKey]),
		ThresholdPercent: threshold,
		SafetyRatio:      cfg.SafetyRatio,
		MinCooldown:      time.Duration(cfg.CooldownMinSeconds) * time.Second,
		MaxCooldown:      time.Duration(cfg.CooldownMaxSeconds) * time.Second,
		Now:              now,
		JitterSeed:       account.ID,
	})
	return deadline
}

type exclusiveCandidate struct {
	account *Account
	lock    *ExclusiveLockState // nil 表示无锁记录
	own     bool                // 当前客户持有
}

// selectAccountExclusive 是专属锁定调度的选号入口。公开组不进此路径。
// 语义：亲和优先、换号不排队、空闲接管、满载抢占、忙碌立即报错、
// 锁存储故障 fail-closed。不发 WaitPlan。
func (s *GatewayService) selectAccountExclusive(ctx context.Context, group *Group, groupID *int64, sessionHash, requestedModel string, excludedIDs map[int64]struct{}, metadataUserID string, sub2apiUserID int64) (*AccountSelectionResult, error) {
	cfg := group.ExclusiveConfig()
	owner, _, _ := exclusiveIdentity(ctx, sub2apiUserID)
	if owner == "" {
		// 无客户身份无法建立独占锁，fail-closed。
		return nil, &ExclusiveBusyError{RetryAfter: 30 * time.Second, Reason: "no_customer_identity"}
	}
	if s.exclusiveLockCache == nil {
		slog.Error("exclusive_scheduling_lock_cache_unavailable", "group_id", group.ID)
		return nil, &ExclusiveBusyError{RetryAfter: 30 * time.Second, Reason: "lock_store_unavailable"}
	}
	sessionKey := exclusiveSessionKey(metadataUserID)
	now := time.Now()

	accounts, _, err := s.listSchedulableAccounts(ctx, groupID, PlatformAnthropic, false)
	if err != nil {
		return nil, err
	}
	// 首期仅 anthropic 账号进专属池：mixed 列表中的 antigravity 账号排除。
	filtered := accounts[:0]
	for i := range accounts {
		if accounts[i].Platform == PlatformAnthropic {
			filtered = append(filtered, accounts[i])
		}
	}
	accounts = filtered
	if len(accounts) == 0 {
		return nil, ErrNoAvailableAccounts
	}
	ctx = s.withWindowCostPrefetch(ctx, accounts)
	ctx = s.withRPMPrefetch(ctx, accounts)

	ids := make([]int64, 0, len(accounts))
	for i := range accounts {
		ids = append(ids, accounts[i].ID)
	}
	lockStates, err := s.exclusiveLockCache.GetLockStates(ctx, ids)
	if err != nil {
		// fail-closed：读不到锁状态就不能证明独占，返回忙碌并告警。
		slog.Error("exclusive_scheduling_lock_read_failed", "group_id", group.ID, "error", err)
		return nil, &ExclusiveBusyError{RetryAfter: 15 * time.Second, Reason: "lock_store_unavailable"}
	}
	affinityID, _ := s.exclusiveLockCache.GetAffinity(ctx, group.ID, owner, sessionKey)

	needsUpstreamCheck := s.needsUpstreamChannelRestrictionCheck(ctx, groupID)
	candidates := make([]exclusiveCandidate, 0, len(accounts))
	for i := range accounts {
		acc := &accounts[i]
		if _, excluded := excludedIDs[acc.ID]; excluded {
			continue
		}
		lock := lockStates[acc.ID]
		own := lock != nil && lock.Owner == owner
		// 窗口费用/RPM 三态门：持有者续用按 sticky 口径，新 claim 按非粘性。
		if !s.isAccountSchedulableForSelection(acc) ||
			!s.isGatewayAccountProfitEligible(ctx, acc) ||
			(requestedModel != "" && !s.isModelSupportedByAccountWithContext(ctx, acc, requestedModel)) ||
			(needsUpstreamCheck && s.isUpstreamModelRestrictedByChannel(ctx, *groupID, acc, requestedModel)) ||
			!s.isAccountSchedulableForModelSelection(ctx, acc, requestedModel) ||
			!s.isAccountSchedulableForQuota(acc) ||
			!s.isAccountSchedulableForWindowCost(ctx, acc, own) ||
			!s.isAccountSchedulableForRPMWithLimit(ctx, acc, own, cfg.AccountRPM(acc.ID)) {
			continue
		}
		candidates = append(candidates, exclusiveCandidate{account: acc, lock: lock, own: own})
	}
	if len(candidates) == 0 {
		return nil, ErrNoAvailableAccounts
	}

	// 排序：亲和账号 > 自有锁 > 无锁/已空闲过期 > 他人锁定（空闲越久越靠前，
	// 便于抢占轮次直接取最久者）。同档内优先级小者先、久未用者先，
	// 摊匀用量而非集中榨单号。
	idleOf := func(c exclusiveCandidate) time.Duration {
		if c.lock == nil || c.lock.LastActiveAt.IsZero() {
			return time.Duration(1<<62 - 1)
		}
		return now.Sub(c.lock.LastActiveAt)
	}
	rank := func(c exclusiveCandidate) int {
		switch {
		case affinityID > 0 && c.account.ID == affinityID:
			return 0
		case c.own:
			return 1
		case c.lock == nil:
			return 2
		case idleOf(c) >= time.Duration(cfg.AccountIdleReleaseMinutes(c.account.ID))*time.Minute && c.lock.Inflight == 0:
			return 3
		default:
			return 4
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		ri, rj := rank(candidates[i]), rank(candidates[j])
		if ri != rj {
			return ri < rj
		}
		if ri == 4 {
			return idleOf(candidates[i]) > idleOf(candidates[j])
		}
		a, b := candidates[i].account, candidates[j].account
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		switch {
		case a.LastUsedAt == nil && b.LastUsedAt != nil:
			return true
		case a.LastUsedAt != nil && b.LastUsedAt == nil:
			return false
		case a.LastUsedAt == nil && b.LastUsedAt == nil:
			return a.ID < b.ID
		default:
			return a.LastUsedAt.Before(*b.LastUsedAt)
		}
	})

	requestID := exclusiveRequestID()
	lockTTL := exclusiveLockTTL(cfg)
	tryClaim := func(c exclusiveCandidate, allowPreempt bool) (*AccountSelectionResult, ExclusiveClaimCode, error) {
		code, err := s.exclusiveLockCache.Claim(ctx, ExclusiveClaimRequest{
			AccountID:     c.account.ID,
			Owner:         owner,
			SessionKey:    sessionKey,
			RequestID:     requestID,
			IdleRelease:   time.Duration(cfg.AccountIdleReleaseMinutes(c.account.ID)) * time.Minute,
			PreemptIdle:   time.Duration(cfg.PreemptIdleMinutes) * time.Minute,
			AllowPreempt:  allowPreempt,
			MaxInflight:   cfg.AccountLockConcurrency(c.account.ID),
			NotBefore:     s.exclusiveFunnelNotBefore(ctx, c.account, cfg, now),
			MinGapSeconds: cfg.CooldownMinSeconds,
			LockTTL:       lockTTL,
		})
		if err != nil {
			return nil, code, err
		}
		if code != ExclusiveClaimAcquired && code != ExclusiveClaimContinued {
			return nil, code, nil
		}
		// 锁已获得，再抢账号并发槽；失败回滚锁 inflight。
		slot, slotErr := s.tryAcquireAccountSlot(ctx, c.account.ID, c.account.Concurrency)
		if slotErr != nil || !slot.Acquired {
			_ = s.exclusiveLockCache.Release(ctx, c.account.ID, owner, requestID, lockTTL)
			if slotErr != nil {
				return nil, code, slotErr
			}
			return nil, ExclusiveClaimBusy, nil
		}
		if !s.checkAndRegisterSession(ctx, c.account, sessionHash) {
			slot.ReleaseFunc()
			_ = s.exclusiveLockCache.Release(ctx, c.account.ID, owner, requestID, lockTTL)
			return nil, ExclusiveClaimBusy, nil
		}
		_ = s.exclusiveLockCache.SetAffinity(ctx, group.ID, owner, sessionKey, c.account.ID, exclusiveAffinityTTL)
		accountID := c.account.ID
		release := func() {
			slot.ReleaseFunc()
			relCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = s.exclusiveLockCache.Release(relCtx, accountID, owner, requestID, lockTTL)
		}
		result, err := s.newSelectionResult(ctx, &group.ID, c.account, true, release, nil)
		if err != nil {
			// newSelectionResult 在 hydrate 失败时已调用 release。
			return nil, code, err
		}
		slog.Debug("exclusive_scheduling_selected",
			"group_id", group.ID, "account_id", accountID,
			"claim_code", int(code), "preempt", allowPreempt)
		return result, code, nil
	}

	// 第一轮：不抢占（亲和/自有/无锁/空闲接管）。
	for _, c := range candidates {
		if rank(c) == 4 {
			continue
		}
		result, _, err := tryClaim(c, false)
		if err != nil {
			slog.Error("exclusive_scheduling_claim_failed", "group_id", group.ID, "account_id", c.account.ID, "error", err)
			return nil, &ExclusiveBusyError{RetryAfter: 15 * time.Second, Reason: "lock_store_unavailable"}
		}
		if result != nil {
			return result, nil
		}
	}
	// 第二轮：满载抢占空闲超阈值且无在途的锁（已按空闲降序）。
	for _, c := range candidates {
		if rank(c) != 4 || c.lock == nil || c.lock.Inflight > 0 {
			continue
		}
		if idleOf(c) < time.Duration(cfg.PreemptIdleMinutes)*time.Minute {
			continue
		}
		result, _, err := tryClaim(c, true)
		if err != nil {
			slog.Error("exclusive_scheduling_preempt_failed", "group_id", group.ID, "account_id", c.account.ID, "error", err)
			return nil, &ExclusiveBusyError{RetryAfter: 15 * time.Second, Reason: "lock_store_unavailable"}
		}
		if result != nil {
			return result, nil
		}
	}

	// 全池忙碌：估算最早可抢占时刻作为 Retry-After。
	retryAfter := 30 * time.Second
	for _, c := range candidates {
		if c.lock == nil || c.own {
			continue
		}
		wait := time.Duration(cfg.PreemptIdleMinutes)*time.Minute - idleOf(c)
		if wait > 0 && wait < retryAfter {
			retryAfter = wait
		}
	}
	if retryAfter < 5*time.Second {
		retryAfter = 5 * time.Second
	}
	if retryAfter > 60*time.Second {
		retryAfter = 60 * time.Second
	}
	return nil, &ExclusiveBusyError{RetryAfter: retryAfter, Reason: "all_accounts_locked"}
}

// selectExclusiveAccountOnly 服务无槽位生命周期的选号路径（如 count-tokens
// 的 SelectAccountForModel）：仍须 claim 独占锁防绕过，inflight 由定时器
// 在短窗口后自动注销，锁本身保留给该客户后续真实请求续用。
func (s *GatewayService) selectExclusiveAccountOnly(ctx context.Context, group *Group, groupID *int64, sessionHash, requestedModel string, excludedIDs map[int64]struct{}) (*Account, error) {
	result, err := s.selectAccountExclusive(ctx, group, groupID, sessionHash, requestedModel, excludedIDs, "", 0)
	if err != nil {
		return nil, err
	}
	if result.ReleaseFunc != nil {
		release := result.ReleaseFunc
		time.AfterFunc(90*time.Second, release)
	}
	return result.Account, nil
}

// SetExclusiveLockCache 注入专属锁存储（wire provider 调用）。
// 未注入时专属分组 fail-closed 返回忙碌，共享分组不受影响。
func (s *GatewayService) SetExclusiveLockCache(cache ExclusiveLockCache) {
	s.exclusiveLockCache = cache
}
