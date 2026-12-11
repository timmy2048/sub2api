package service

import (
	"context"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// 专属账号健康预警：周期评估专属调度分组内账号的上游错误画像，持续异常时
// 提前摘出轮换（SetTempUnschedulable）并邮件通知管理员，赶在上游封号前处理。
// 增量价值在 5xx 持续失败（现网只打日志不标记账号）与 401/403 尖峰；
// 429/529 有内置窗口处理，不在此重复触发。同一循环顺带采样并发峰值
// 写 rollup 供用量看板。
const (
	accountHealthEvalInterval    = 60 * time.Second
	accountHealthWindow          = 15 * time.Minute
	accountHealthMinSamples      = 20
	accountHealthMinServer5xx    = 10
	accountHealthMinAuthErrors   = 5
	accountHealthErrorRateThresh = 0.5
	accountHealthBreachStreak    = 2 // 连续评估命中次数，防瞬时抖动误摘
	accountHealthParkDuration    = 30 * time.Minute
	accountHealthEmailCooldown   = time.Hour
	accountHealthLeaderLockKey   = "exclusive:health:evaluator:leader"
	accountHealthLeaderLockTTL   = 90 * time.Second
)

type accountHealthState struct {
	consecutiveBreaches int
	firing              bool
	lastEmailAt         time.Time
}

// AccountHealthEvaluatorService 是专属账号健康评估器。
type AccountHealthEvaluatorService struct {
	repo               ExclusiveUsageRepository
	accountRepo        AccountRepository
	rateLimitService   *RateLimitService
	emailService       *EmailService
	settingRepo        SettingRepository
	settingService     *SettingService
	concurrencyService *ConcurrencyService
	redisClient        *redis.Client
	instanceID         string

	stopCh    chan struct{}
	startOnce sync.Once
	stopOnce  sync.Once
	wg        sync.WaitGroup

	mu     sync.Mutex
	states map[int64]*accountHealthState
}

func NewAccountHealthEvaluatorService(
	repo ExclusiveUsageRepository,
	accountRepo AccountRepository,
	rateLimitService *RateLimitService,
	emailService *EmailService,
	settingRepo SettingRepository,
	settingService *SettingService,
	concurrencyService *ConcurrencyService,
	redisClient *redis.Client,
) *AccountHealthEvaluatorService {
	return &AccountHealthEvaluatorService{
		repo:               repo,
		accountRepo:        accountRepo,
		rateLimitService:   rateLimitService,
		emailService:       emailService,
		settingRepo:        settingRepo,
		settingService:     settingService,
		concurrencyService: concurrencyService,
		redisClient:        redisClient,
		instanceID:         uuid.NewString(),
		states:             make(map[int64]*accountHealthState),
	}
}

func (s *AccountHealthEvaluatorService) Start() {
	if s == nil {
		return
	}
	s.startOnce.Do(func() {
		s.stopCh = make(chan struct{})
		s.wg.Add(1)
		go s.run()
	})
}

func (s *AccountHealthEvaluatorService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		if s.stopCh != nil {
			close(s.stopCh)
		}
	})
	s.wg.Wait()
}

func (s *AccountHealthEvaluatorService) run() {
	defer s.wg.Done()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			s.evaluateOnce()
			timer.Reset(accountHealthEvalInterval)
		case <-s.stopCh:
			return
		}
	}
}

// acquireLeader 多实例时仅 leader 评估/采样；无 Redis 时单实例直接运行。
func (s *AccountHealthEvaluatorService) acquireLeader(ctx context.Context) bool {
	if s.redisClient == nil {
		return true
	}
	ok, err := s.redisClient.SetNX(ctx, accountHealthLeaderLockKey, s.instanceID, accountHealthLeaderLockTTL).Result()
	if err != nil {
		slog.Warn("account_health_leader_lock_failed", "error", err)
		return false
	}
	if ok {
		return true
	}
	// 已是 leader 时续期。
	cur, err := s.redisClient.Get(ctx, accountHealthLeaderLockKey).Result()
	if err == nil && cur == s.instanceID {
		_ = s.redisClient.Expire(ctx, accountHealthLeaderLockKey, accountHealthLeaderLockTTL).Err()
		return true
	}
	return false
}

func (s *AccountHealthEvaluatorService) evaluateOnce() {
	if s == nil || s.repo == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if !s.acquireLeader(ctx) {
		return
	}
	refs, err := s.repo.ListExclusiveAccounts(ctx, 0)
	if err != nil {
		slog.Warn("account_health_list_failed", "error", err)
		return
	}
	if len(refs) == 0 {
		return
	}
	ids := make([]int64, 0, len(refs))
	byID := make(map[int64]ExclusiveAccountRef, len(refs))
	for _, r := range refs {
		if _, dup := byID[r.AccountID]; dup {
			continue
		}
		byID[r.AccountID] = r
		ids = append(ids, r.AccountID)
	}
	s.sampleConcurrencyPeaks(ctx, ids)

	since := time.Now().Add(-accountHealthWindow)
	errStats, err := s.repo.GetAccountErrorStatsBatch(ctx, ids, since)
	if err != nil {
		slog.Warn("account_health_error_stats_failed", "error", err)
		return
	}
	success, err := s.repo.GetAccountSuccessCountsBatch(ctx, ids, since)
	if err != nil {
		slog.Warn("account_health_success_stats_failed", "error", err)
		return
	}
	for _, id := range ids {
		s.evaluateAccount(ctx, byID[id], errStats[id], success[id])
	}
}

// sampleConcurrencyPeaks 采样当前并发并抬升小时桶峰值（看板数据源）。
func (s *AccountHealthEvaluatorService) sampleConcurrencyPeaks(ctx context.Context, ids []int64) {
	if s.concurrencyService == nil {
		return
	}
	counts, err := s.concurrencyService.GetAccountConcurrencyBatch(ctx, ids)
	if err != nil {
		slog.Warn("account_health_concurrency_sample_failed", "error", err)
		return
	}
	bucket := time.Now().UTC().Truncate(time.Hour)
	for id, count := range counts {
		if count <= 0 {
			continue
		}
		if err := s.repo.UpsertConcurrencyPeak(ctx, id, bucket, count); err != nil {
			slog.Warn("account_health_concurrency_rollup_failed", "account_id", id, "error", err)
		}
	}
}

// accountHealthBreach 判定账号是否命中健康异常（纯函数，便于测试）。
// 返回命中与原因。最小样本量防小流量误摘。
func accountHealthBreach(stats AccountErrorStats, success int64) (bool, string) {
	total := stats.TotalErrors + success
	if stats.Auth401403 >= accountHealthMinAuthErrors {
		return true, fmt.Sprintf("auth_error_spike: %d upstream 401/403 in %s", stats.Auth401403, accountHealthWindow)
	}
	if total < accountHealthMinSamples {
		return false, ""
	}
	if stats.Server5xx >= accountHealthMinServer5xx {
		rate := float64(stats.TotalErrors) / float64(total)
		if rate >= accountHealthErrorRateThresh {
			return true, fmt.Sprintf("server_5xx_sustained: %d upstream 5xx, error rate %.0f%% in %s",
				stats.Server5xx, rate*100, accountHealthWindow)
		}
	}
	return false, ""
}

func (s *AccountHealthEvaluatorService) evaluateAccount(ctx context.Context, ref ExclusiveAccountRef, stats AccountErrorStats, success int64) {
	breached, reason := accountHealthBreach(stats, success)

	s.mu.Lock()
	st := s.states[ref.AccountID]
	if st == nil {
		st = &accountHealthState{}
		s.states[ref.AccountID] = st
	}
	if breached {
		st.consecutiveBreaches++
	} else {
		st.consecutiveBreaches = 0
	}
	shouldFire := breached && st.consecutiveBreaches >= accountHealthBreachStreak && !st.firing
	shouldResolve := !breached && st.firing
	if shouldFire {
		st.firing = true
	}
	if shouldResolve {
		st.firing = false
	}
	emailDue := (shouldFire || shouldResolve) && time.Since(st.lastEmailAt) >= accountHealthEmailCooldown
	if emailDue {
		st.lastEmailAt = time.Now()
	}
	s.mu.Unlock()

	if shouldFire {
		until := time.Now().Add(accountHealthParkDuration)
		fullReason := "exclusive_health: " + reason
		if s.accountRepo != nil {
			if err := s.accountRepo.SetTempUnschedulable(ctx, ref.AccountID, until, fullReason); err != nil {
				slog.Warn("account_health_park_failed", "account_id", ref.AccountID, "error", err)
			}
		}
		if s.rateLimitService != nil {
			s.rateLimitService.NotifyAccountSchedulingBlocked(&Account{ID: ref.AccountID}, until, "exclusive_health")
		}
		slog.Warn("account_health_parked", "account_id", ref.AccountID, "name", ref.Name, "reason", reason, "until", until)
	}
	if emailDue {
		s.sendHealthEmail(ctx, ref, reason, shouldFire)
	}
}

func (s *AccountHealthEvaluatorService) sendHealthEmail(ctx context.Context, ref ExclusiveAccountRef, reason string, firing bool) {
	if s.emailService == nil || s.settingRepo == nil {
		return
	}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyAccountQuotaNotifyEmails)
	if err != nil || strings.TrimSpace(raw) == "" || raw == "[]" {
		return
	}
	recipients := filterVerifiedEmails(ParseNotifyEmails(raw))
	if len(recipients) == 0 {
		return
	}
	siteName := defaultSiteName
	if s.settingService != nil {
		if name := s.settingService.GetSiteName(ctx); name != "" {
			siteName = name
		}
	}
	var subject, body string
	if firing {
		subject = fmt.Sprintf("[%s] 专属账号健康预警 / Exclusive Account Health Alert - %s",
			sanitizeEmailHeader(siteName), sanitizeEmailHeader(ref.Name))
		body = fmt.Sprintf(`<p>专属账号 <strong>%s</strong>（ID %d）出现持续上游异常，已提前摘出轮换 %s。</p><p>原因：%s</p><p>请尽快检查账号状态，避免上游进一步处置。</p>`,
			html.EscapeString(ref.Name), ref.AccountID, accountHealthParkDuration, html.EscapeString(reason))
	} else {
		subject = fmt.Sprintf("[%s] 专属账号健康恢复 / Exclusive Account Recovered - %s",
			sanitizeEmailHeader(siteName), sanitizeEmailHeader(ref.Name))
		body = fmt.Sprintf(`<p>专属账号 <strong>%s</strong>（ID %d）健康指标已恢复正常。</p>`,
			html.EscapeString(ref.Name), ref.AccountID)
	}
	for _, to := range recipients {
		if err := s.emailService.SendAuthEmail(ctx, to, subject, body); err != nil {
			slog.Error("account_health_email_failed", "to", to, "account_id", ref.AccountID, "error", err)
		}
	}
}
