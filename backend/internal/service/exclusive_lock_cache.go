package service

import (
	"context"
	"time"
)

// ExclusiveLockState 是专属锁定调度中单个账号的锁状态快照。
type ExclusiveLockState struct {
	Owner        string
	SessionKey   string
	LastActiveAt time.Time
	Inflight     int
}

// ExclusiveClaimCode 是锁 claim 的结果码。
type ExclusiveClaimCode int

const (
	// ExclusiveClaimBusy 账号被其他客户锁定且不可抢占/接管。
	ExclusiveClaimBusy ExclusiveClaimCode = 0
	// ExclusiveClaimAcquired 成功获得锁（新锁、空闲接管或抢占）。
	ExclusiveClaimAcquired ExclusiveClaimCode = 1
	// ExclusiveClaimContinued 同一持有者续用已有锁。
	ExclusiveClaimContinued ExclusiveClaimCode = 2
	// ExclusiveClaimInflightFull 持有者锁内并发已达上限。
	ExclusiveClaimInflightFull ExclusiveClaimCode = -1
	// ExclusiveClaimCooldown 账号处于漏斗冷却期，新持有者暂不可 claim。
	ExclusiveClaimCooldown ExclusiveClaimCode = -2
)

// ExclusiveClaimRequest 描述一次锁 claim。所有时长判定在 Redis Lua 内用
// 服务器时间完成，避免多实例时钟漂移。
type ExclusiveClaimRequest struct {
	AccountID  int64
	Owner      string // 客户身份：u{userID}:k{apiKeyID}
	SessionKey string // 稳定会话标识；不稳定时为客户级常量
	RequestID  string // 本次请求的 inflight 成员标识

	// IdleRelease 空闲达到该时长且无在途请求时，锁可被新客户接管。
	IdleRelease time.Duration
	// PreemptIdle 满载抢占阈值；仅 AllowPreempt 时生效。
	PreemptIdle  time.Duration
	AllowPreempt bool
	// MaxInflight 锁内并发上限，0 表示不由锁限制（账号并发槽仍生效）。
	MaxInflight int
	// NotBefore 漏斗冷却截止时刻：新持有者在该时刻前不可 claim，
	// 同一持有者续用不受影响。零值表示无冷却。
	NotBefore time.Time
	// MinGapSeconds 新持有者与上次活动之间的最小间隔（冷却下限），
	// 仅当锁记录仍存在（有上次活动时间）时生效。
	MinGapSeconds int
	// LockTTL 锁记录保留时长，须覆盖空闲释放+冷却上限，使 last_active
	// 在冷却判定窗口内可读。
	LockTTL time.Duration
}

// ExclusiveLockCache 是专属锁定调度的锁存储。实现必须 fail-closed：
// 存储故障时返回 error，由调度层映射为忙碌错误，绝不放行共享。
type ExclusiveLockCache interface {
	// Claim 原子尝试获得账号锁并登记一个 inflight 请求。
	Claim(ctx context.Context, req ExclusiveClaimRequest) (ExclusiveClaimCode, error)
	// Release 注销 inflight 请求并刷新 last_active（仅当 owner 仍匹配）。
	Release(ctx context.Context, accountID int64, owner, requestID string, lockTTL time.Duration) error
	// GetLockStates 批量读取候选账号锁状态（无锁的账号不在结果中）。
	GetLockStates(ctx context.Context, accountIDs []int64) (map[int64]*ExclusiveLockState, error)
	// GetAffinity 读取亲和绑定（无绑定返回 0, nil）。
	GetAffinity(ctx context.Context, groupID int64, owner, sessionKey string) (int64, error)
	// SetAffinity 写入亲和绑定。
	SetAffinity(ctx context.Context, groupID int64, owner, sessionKey string, accountID int64, ttl time.Duration) error
}
