package repository

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
)

// 专属锁定调度 Redis 键：
//   - exclusive:lock:account:{id}     HASH{owner,session,last_active}
//   - exclusive:inflight:account:{id} ZSET member=requestID score=开始时刻
//   - exclusive:affinity:{groupID}:{owner}:{sessionKey} STRING accountID
//
// 锁记录在释放时不删除，只刷新 last_active 并靠 TTL 过期，使漏斗冷却的
// 最小间隔判定在窗口内可读。接管/抢占都要求 inflight=0，保护长流式请求。
const (
	exclusiveLockKeyPrefix     = "exclusive:lock:account:"
	exclusiveInflightKeyPrefix = "exclusive:inflight:account:"
	exclusiveAffinityKeyPrefix = "exclusive:affinity:"
	// inflight 成员 reap 阈值：进程崩溃遗留的成员超过该时长视为已结束。
	exclusiveInflightReapSeconds = 1800
)

var (
	// exclusiveClaimScript 原子 claim：
	// KEYS[1]=lock HASH, KEYS[2]=inflight ZSET
	// ARGV: owner, sessionKey, requestID, idleReleaseSec, preemptIdleSec,
	//       allowPreempt(0/1), maxInflight, notBeforeUnix, minGapSec, lockTTLSec
	// 返回 code: 1=新获得 2=同持有者续用 0=被锁 -1=锁内并发满 -2=冷却中
	exclusiveClaimScript = redis.NewScript(`
		redis.replicate_commands()
		local lockKey = KEYS[1]
		local inflightKey = KEYS[2]
		local owner = ARGV[1]
		local sessionKey = ARGV[2]
		local requestID = ARGV[3]
		local idleRelease = tonumber(ARGV[4])
		local preemptIdle = tonumber(ARGV[5])
		local allowPreempt = tonumber(ARGV[6])
		local maxInflight = tonumber(ARGV[7])
		local notBefore = tonumber(ARGV[8])
		local minGap = tonumber(ARGV[9])
		local lockTTL = tonumber(ARGV[10])

		local t = redis.call('TIME')
		local now = tonumber(t[1])

		redis.call('ZREMRANGEBYSCORE', inflightKey, '-inf', now - 1800)
		local inflight = redis.call('ZCARD', inflightKey)

		local curOwner = redis.call('HGET', lockKey, 'owner')
		local lastActive = tonumber(redis.call('HGET', lockKey, 'last_active') or '0')

		local function acquire(code)
			redis.call('HSET', lockKey, 'owner', owner, 'session', sessionKey, 'last_active', now)
			redis.call('EXPIRE', lockKey, lockTTL)
			redis.call('ZADD', inflightKey, now, requestID)
			redis.call('EXPIRE', inflightKey, lockTTL)
			return code
		end

		if curOwner == owner then
			if maxInflight > 0 and inflight >= maxInflight then
				return -1
			end
			return acquire(2)
		end

		-- 新持有者：先过漏斗冷却（截止时刻 + 最小间隔），冷却期内不接管。
		if notBefore > 0 and now < notBefore then
			return -2
		end
		if curOwner ~= false and lastActive > 0 and minGap > 0 and now - lastActive < minGap then
			return -2
		end

		if curOwner == false then
			if inflight > 0 then
				-- 锁记录已过期但仍有在途请求（异常残留），保守视为被锁。
				return 0
			end
			return acquire(1)
		end

		-- 他人持有：仅当无在途且空闲达到接管/抢占阈值时可夺锁。
		if inflight > 0 then
			return 0
		end
		local idle = now - lastActive
		if idle >= idleRelease then
			return acquire(1)
		end
		if allowPreempt == 1 and idle >= preemptIdle then
			return acquire(1)
		end
		return 0
	`)

	// exclusiveReleaseScript 注销 inflight 并刷新 last_active（owner 匹配时）。
	// KEYS[1]=lock HASH, KEYS[2]=inflight ZSET
	// ARGV: owner, requestID, lockTTLSec
	exclusiveReleaseScript = redis.NewScript(`
		redis.replicate_commands()
		local lockKey = KEYS[1]
		local inflightKey = KEYS[2]
		local owner = ARGV[1]
		local requestID = ARGV[2]
		local lockTTL = tonumber(ARGV[3])
		local t = redis.call('TIME')
		local now = tonumber(t[1])
		redis.call('ZREM', inflightKey, requestID)
		if redis.call('HGET', lockKey, 'owner') == owner then
			redis.call('HSET', lockKey, 'last_active', now)
			redis.call('EXPIRE', lockKey, lockTTL)
			redis.call('EXPIRE', inflightKey, lockTTL)
		end
		return 1
	`)
)

type exclusiveLockCache struct {
	rdb *redis.Client
}

// NewExclusiveLockCache 创建专属锁定调度的 Redis 锁存储。
func NewExclusiveLockCache(rdb *redis.Client) service.ExclusiveLockCache {
	return &exclusiveLockCache{rdb: rdb}
}

func exclusiveLockKey(accountID int64) string {
	return exclusiveLockKeyPrefix + strconv.FormatInt(accountID, 10)
}

func exclusiveInflightKey(accountID int64) string {
	return exclusiveInflightKeyPrefix + strconv.FormatInt(accountID, 10)
}

func exclusiveAffinityKey(groupID int64, owner, sessionKey string) string {
	return fmt.Sprintf("%s%d:%s:%s", exclusiveAffinityKeyPrefix, groupID, owner, sessionKey)
}

func (c *exclusiveLockCache) Claim(ctx context.Context, req service.ExclusiveClaimRequest) (service.ExclusiveClaimCode, error) {
	if c.rdb == nil {
		return service.ExclusiveClaimBusy, fmt.Errorf("exclusive lock cache: redis unavailable")
	}
	allowPreempt := 0
	if req.AllowPreempt {
		allowPreempt = 1
	}
	var notBefore int64
	if !req.NotBefore.IsZero() {
		notBefore = req.NotBefore.Unix()
	}
	lockTTL := int64(req.LockTTL / time.Second)
	if lockTTL <= 0 {
		lockTTL = 7200
	}
	res, err := exclusiveClaimScript.Run(ctx, c.rdb,
		[]string{exclusiveLockKey(req.AccountID), exclusiveInflightKey(req.AccountID)},
		req.Owner, req.SessionKey, req.RequestID,
		int64(req.IdleRelease/time.Second), int64(req.PreemptIdle/time.Second),
		allowPreempt, req.MaxInflight, notBefore, req.MinGapSeconds, lockTTL,
	).Int64()
	if err != nil {
		return service.ExclusiveClaimBusy, err
	}
	return service.ExclusiveClaimCode(res), nil
}

func (c *exclusiveLockCache) Release(ctx context.Context, accountID int64, owner, requestID string, lockTTL time.Duration) error {
	if c.rdb == nil {
		return fmt.Errorf("exclusive lock cache: redis unavailable")
	}
	ttl := int64(lockTTL / time.Second)
	if ttl <= 0 {
		ttl = 7200
	}
	return exclusiveReleaseScript.Run(ctx, c.rdb,
		[]string{exclusiveLockKey(accountID), exclusiveInflightKey(accountID)},
		owner, requestID, ttl,
	).Err()
}

func (c *exclusiveLockCache) GetLockStates(ctx context.Context, accountIDs []int64) (map[int64]*service.ExclusiveLockState, error) {
	out := make(map[int64]*service.ExclusiveLockState, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	if c.rdb == nil {
		return nil, fmt.Errorf("exclusive lock cache: redis unavailable")
	}
	pipe := c.rdb.Pipeline()
	hashCmds := make([]*redis.MapStringStringCmd, len(accountIDs))
	inflightCmds := make([]*redis.IntCmd, len(accountIDs))
	for i, id := range accountIDs {
		hashCmds[i] = pipe.HGetAll(ctx, exclusiveLockKey(id))
		inflightCmds[i] = pipe.ZCard(ctx, exclusiveInflightKey(id))
	}
	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return nil, err
	}
	for i, id := range accountIDs {
		m, err := hashCmds[i].Result()
		if err != nil || len(m) == 0 || m["owner"] == "" {
			continue
		}
		st := &service.ExclusiveLockState{Owner: m["owner"], SessionKey: m["session"]}
		if v, err := strconv.ParseInt(m["last_active"], 10, 64); err == nil && v > 0 {
			st.LastActiveAt = time.Unix(v, 0)
		}
		if n, err := inflightCmds[i].Result(); err == nil {
			st.Inflight = int(n)
		}
		out[id] = st
	}
	return out, nil
}

func (c *exclusiveLockCache) GetAffinity(ctx context.Context, groupID int64, owner, sessionKey string) (int64, error) {
	if c.rdb == nil {
		return 0, fmt.Errorf("exclusive lock cache: redis unavailable")
	}
	v, err := c.rdb.Get(ctx, exclusiveAffinityKey(groupID, owner, sessionKey)).Int64()
	if err == redis.Nil {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return v, nil
}

func (c *exclusiveLockCache) SetAffinity(ctx context.Context, groupID int64, owner, sessionKey string, accountID int64, ttl time.Duration) error {
	if c.rdb == nil {
		return fmt.Errorf("exclusive lock cache: redis unavailable")
	}
	return c.rdb.Set(ctx, exclusiveAffinityKey(groupID, owner, sessionKey), accountID, ttl).Err()
}
