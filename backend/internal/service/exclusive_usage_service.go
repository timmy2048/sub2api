package service

import (
	"context"
	"time"
)

// ExclusiveAccountRef 是专属调度分组内账号的引用信息。
type ExclusiveAccountRef struct {
	AccountID int64
	GroupID   int64
	Name      string
	Platform  string
	Status    string
	// Utilization 最新 5h 利用率（0-1）；nil 表示未知（无采样），
	// 展示层必须显示 unknown，不能当作 0 或健康。
	Utilization *float64
	SampledAt   *time.Time
}

// AccountErrorStats 是账号在窗口内的上游错误分类计数。
type AccountErrorStats struct {
	TotalErrors int64
	Server5xx   int64 // 上游 5xx（不含 529 过载，529 有内置冷却）
	Auth401403  int64
	Rate429     int64
}

// AccountHourlyUsage 是账号单小时用量聚合（UTC 小时桶）。
type AccountHourlyUsage struct {
	AccountID    int64
	Hour         time.Time
	Requests     int64
	InputTokens  int64
	OutputTokens int64
	TotalCost    float64
}

// AccountUsageTotals 是账号窗口内用量汇总。
type AccountUsageTotals struct {
	Requests     int64
	InputTokens  int64
	OutputTokens int64
	TotalCost    float64
}

// ExclusiveUsageRepository 提供专属看板与健康预警的数据访问。
type ExclusiveUsageRepository interface {
	// ListExclusiveAccounts 列出所有专属调度分组内的账号（groupID>0 时限定分组）。
	ListExclusiveAccounts(ctx context.Context, groupID int64) ([]ExclusiveAccountRef, error)
	// GetAccountErrorStatsBatch 批量统计上游错误分类（ops_error_logs）。
	GetAccountErrorStatsBatch(ctx context.Context, accountIDs []int64, since time.Time) (map[int64]AccountErrorStats, error)
	// GetAccountSuccessCountsBatch 批量统计成功请求数（usage_logs），作错误率分母。
	GetAccountSuccessCountsBatch(ctx context.Context, accountIDs []int64, since time.Time) (map[int64]int64, error)
	// GetAccountHourlyUsage 多账号按 UTC 小时聚合用量。
	GetAccountHourlyUsage(ctx context.Context, accountIDs []int64, since time.Time) ([]AccountHourlyUsage, error)
	// GetAccountUsageTotalsBatch 多账号窗口用量汇总。
	GetAccountUsageTotalsBatch(ctx context.Context, accountIDs []int64, since time.Time) (map[int64]AccountUsageTotals, error)
	// UpsertConcurrencyPeak 写入/抬升小时桶并发峰值。
	UpsertConcurrencyPeak(ctx context.Context, accountID int64, bucketStart time.Time, peak int) error
	// GetConcurrencyPeaks 读取窗口内小时桶并发峰值，key 为 accountID。
	GetConcurrencyPeaks(ctx context.Context, accountIDs []int64, since time.Time) (map[int64]map[time.Time]int, error)
}

// ExclusiveUsageHour 是看板单小时数据点。
type ExclusiveUsageHour struct {
	Hour            time.Time `json:"hour"`
	Requests        int64     `json:"requests"`
	TotalCost       float64   `json:"total_cost"`
	PeakConcurrency int       `json:"peak_concurrency"`
}

// ExclusiveUsageAccount 是看板单账号行。
type ExclusiveUsageAccount struct {
	AccountID       int64                `json:"account_id"`
	Name            string               `json:"name"`
	Platform        string               `json:"platform"`
	Status          string               `json:"status"`
	Requests        int64                `json:"requests"`
	InputTokens     int64                `json:"input_tokens"`
	OutputTokens    int64                `json:"output_tokens"`
	TotalCost       float64              `json:"total_cost"`
	PeakConcurrency int                  `json:"peak_concurrency"`
	Utilization     *float64             `json:"utilization"`
	SampledAt       *time.Time           `json:"sampled_at"`
	Hourly          []ExclusiveUsageHour `json:"hourly"`
}

// ExclusiveUsageReport 是看板接口响应。
type ExclusiveUsageReport struct {
	GroupID  int64                   `json:"group_id"`
	Hours    int                     `json:"hours"`
	Accounts []ExclusiveUsageAccount `json:"accounts"`
}

// ExclusiveUsageService 组装专属用量看板数据。
type ExclusiveUsageService struct {
	repo ExclusiveUsageRepository
}

func NewExclusiveUsageService(repo ExclusiveUsageRepository) *ExclusiveUsageService {
	return &ExclusiveUsageService{repo: repo}
}

// GetReport 返回指定专属分组（groupID=0 为全部专属分组）近 hours 小时看板。
// 小时桶为 UTC 口径，与并发 rollup 一致。
func (s *ExclusiveUsageService) GetReport(ctx context.Context, groupID int64, hours int) (*ExclusiveUsageReport, error) {
	if hours <= 0 {
		hours = 24
	}
	if hours > 24*30 {
		hours = 24 * 30
	}
	refs, err := s.repo.ListExclusiveAccounts(ctx, groupID)
	if err != nil {
		return nil, err
	}
	report := &ExclusiveUsageReport{GroupID: groupID, Hours: hours, Accounts: []ExclusiveUsageAccount{}}
	if len(refs) == 0 {
		return report, nil
	}
	ids := make([]int64, 0, len(refs))
	for _, r := range refs {
		ids = append(ids, r.AccountID)
	}
	since := time.Now().UTC().Add(-time.Duration(hours) * time.Hour).Truncate(time.Hour)
	totals, err := s.repo.GetAccountUsageTotalsBatch(ctx, ids, since)
	if err != nil {
		return nil, err
	}
	hourly, err := s.repo.GetAccountHourlyUsage(ctx, ids, since)
	if err != nil {
		return nil, err
	}
	peaks, err := s.repo.GetConcurrencyPeaks(ctx, ids, since)
	if err != nil {
		return nil, err
	}
	hourlyByAccount := make(map[int64]map[time.Time]*ExclusiveUsageHour)
	for _, h := range hourly {
		m := hourlyByAccount[h.AccountID]
		if m == nil {
			m = make(map[time.Time]*ExclusiveUsageHour)
			hourlyByAccount[h.AccountID] = m
		}
		m[h.Hour.UTC()] = &ExclusiveUsageHour{Hour: h.Hour.UTC(), Requests: h.Requests, TotalCost: h.TotalCost}
	}
	for _, ref := range refs {
		row := ExclusiveUsageAccount{
			AccountID:   ref.AccountID,
			Name:        ref.Name,
			Platform:    ref.Platform,
			Status:      ref.Status,
			Utilization: ref.Utilization,
			SampledAt:   ref.SampledAt,
			Hourly:      []ExclusiveUsageHour{},
		}
		if t, ok := totals[ref.AccountID]; ok {
			row.Requests = t.Requests
			row.InputTokens = t.InputTokens
			row.OutputTokens = t.OutputTokens
			row.TotalCost = t.TotalCost
		}
		// 合并用量小时与并发峰值小时，缺失小时不补零（前端按稀疏点绘制）。
		hoursMap := hourlyByAccount[ref.AccountID]
		if hoursMap == nil {
			hoursMap = make(map[time.Time]*ExclusiveUsageHour)
		}
		for bucket, peak := range peaks[ref.AccountID] {
			b := bucket.UTC()
			hp, ok := hoursMap[b]
			if !ok {
				hp = &ExclusiveUsageHour{Hour: b}
				hoursMap[b] = hp
			}
			hp.PeakConcurrency = peak
			if peak > row.PeakConcurrency {
				row.PeakConcurrency = peak
			}
		}
		for _, hp := range hoursMap {
			row.Hourly = append(row.Hourly, *hp)
		}
		sortExclusiveHours(row.Hourly)
		report.Accounts = append(report.Accounts, row)
	}
	return report, nil
}

func sortExclusiveHours(hours []ExclusiveUsageHour) {
	for i := 1; i < len(hours); i++ {
		for j := i; j > 0 && hours[j].Hour.Before(hours[j-1].Hour); j-- {
			hours[j], hours[j-1] = hours[j-1], hours[j]
		}
	}
}
