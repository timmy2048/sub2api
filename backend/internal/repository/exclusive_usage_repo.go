package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// exclusiveUsageRepository 实现 service.ExclusiveUsageRepository（原始 SQL）。
type exclusiveUsageRepository struct {
	db *sql.DB
}

// NewExclusiveUsageRepository 创建专属看板/健康预警数据仓储。
func NewExclusiveUsageRepository(db *sql.DB) service.ExclusiveUsageRepository {
	return &exclusiveUsageRepository{db: db}
}

func (r *exclusiveUsageRepository) ListExclusiveAccounts(ctx context.Context, groupID int64) ([]service.ExclusiveAccountRef, error) {
	query := `
		SELECT a.id, ag.group_id, a.name, a.platform, a.status,
		       (a.extra->>'session_window_utilization')::float8,
		       a.extra->>'passive_usage_sampled_at'
		FROM accounts a
		JOIN account_groups ag ON ag.account_id = a.id
		JOIN groups g ON g.id = ag.group_id
		WHERE g.exclusive_scheduling_enabled = TRUE
		  AND g.platform = 'anthropic'
		  AND a.deleted_at IS NULL
		  AND g.deleted_at IS NULL
		  AND ($1 = 0 OR g.id = $1)
		ORDER BY ag.group_id, a.id`
	rows, err := r.db.QueryContext(ctx, query, groupID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []service.ExclusiveAccountRef
	for rows.Next() {
		var ref service.ExclusiveAccountRef
		var util sql.NullFloat64
		var sampledAt sql.NullString
		if err := rows.Scan(&ref.AccountID, &ref.GroupID, &ref.Name, &ref.Platform, &ref.Status, &util, &sampledAt); err != nil {
			return nil, err
		}
		if util.Valid {
			v := util.Float64
			ref.Utilization = &v
		}
		if sampledAt.Valid && sampledAt.String != "" {
			if t, err := time.Parse(time.RFC3339, sampledAt.String); err == nil {
				ref.SampledAt = &t
			}
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

func (r *exclusiveUsageRepository) GetAccountErrorStatsBatch(ctx context.Context, accountIDs []int64, since time.Time) (map[int64]service.AccountErrorStats, error) {
	out := make(map[int64]service.AccountErrorStats, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	// 上游错误口径与 accountUpstreamErrorPredicate 一致；按上游状态码分类，
	// 529 过载有内置冷却不计入 5xx 健康信号。
	query := `
		SELECT account_id,
		       COUNT(*),
		       COUNT(*) FILTER (WHERE COALESCE(upstream_status_code, status_code) >= 500
		                          AND COALESCE(upstream_status_code, status_code) <> 529),
		       COUNT(*) FILTER (WHERE COALESCE(upstream_status_code, status_code) IN (401, 403)),
		       COUNT(*) FILTER (WHERE COALESCE(upstream_status_code, status_code) = 429)
		FROM ops_error_logs
		WHERE account_id = ANY($1) AND created_at >= $2
		  AND error_owner = 'provider' AND NOT is_business_limited
		GROUP BY account_id`
	rows, err := r.db.QueryContext(ctx, query, pq.Array(accountIDs), since)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var st service.AccountErrorStats
		if err := rows.Scan(&id, &st.TotalErrors, &st.Server5xx, &st.Auth401403, &st.Rate429); err != nil {
			return nil, err
		}
		out[id] = st
	}
	return out, rows.Err()
}

func (r *exclusiveUsageRepository) GetAccountSuccessCountsBatch(ctx context.Context, accountIDs []int64, since time.Time) (map[int64]int64, error) {
	out := make(map[int64]int64, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	query := `
		SELECT account_id, COUNT(*)
		FROM usage_logs
		WHERE account_id = ANY($1) AND created_at >= $2
		GROUP BY account_id`
	rows, err := r.db.QueryContext(ctx, query, pq.Array(accountIDs), since)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, count int64
		if err := rows.Scan(&id, &count); err != nil {
			return nil, err
		}
		out[id] = count
	}
	return out, rows.Err()
}

func (r *exclusiveUsageRepository) GetAccountHourlyUsage(ctx context.Context, accountIDs []int64, since time.Time) ([]service.AccountHourlyUsage, error) {
	if len(accountIDs) == 0 {
		return nil, nil
	}
	// UTC 小时桶口径，与并发 rollup 一致。
	query := `
		SELECT account_id,
		       date_trunc('hour', created_at AT TIME ZONE 'UTC') AS hour_utc,
		       COUNT(*),
		       COALESCE(SUM(input_tokens), 0),
		       COALESCE(SUM(output_tokens), 0),
		       COALESCE(SUM(total_cost), 0)
		FROM usage_logs
		WHERE account_id = ANY($1) AND created_at >= $2
		GROUP BY account_id, hour_utc
		ORDER BY account_id, hour_utc`
	rows, err := r.db.QueryContext(ctx, query, pq.Array(accountIDs), since)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []service.AccountHourlyUsage
	for rows.Next() {
		var h service.AccountHourlyUsage
		if err := rows.Scan(&h.AccountID, &h.Hour, &h.Requests, &h.InputTokens, &h.OutputTokens, &h.TotalCost); err != nil {
			return nil, err
		}
		h.Hour = h.Hour.UTC()
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *exclusiveUsageRepository) GetAccountUsageTotalsBatch(ctx context.Context, accountIDs []int64, since time.Time) (map[int64]service.AccountUsageTotals, error) {
	out := make(map[int64]service.AccountUsageTotals, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	query := `
		SELECT account_id, COUNT(*),
		       COALESCE(SUM(input_tokens), 0),
		       COALESCE(SUM(output_tokens), 0),
		       COALESCE(SUM(total_cost), 0)
		FROM usage_logs
		WHERE account_id = ANY($1) AND created_at >= $2
		GROUP BY account_id`
	rows, err := r.db.QueryContext(ctx, query, pq.Array(accountIDs), since)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var t service.AccountUsageTotals
		if err := rows.Scan(&id, &t.Requests, &t.InputTokens, &t.OutputTokens, &t.TotalCost); err != nil {
			return nil, err
		}
		out[id] = t
	}
	return out, rows.Err()
}

func (r *exclusiveUsageRepository) UpsertConcurrencyPeak(ctx context.Context, accountID int64, bucketStart time.Time, peak int) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO account_concurrency_rollup (account_id, bucket_start, peak_concurrency, sample_count, updated_at)
		VALUES ($1, $2, $3, 1, NOW())
		ON CONFLICT (account_id, bucket_start) DO UPDATE
		SET peak_concurrency = GREATEST(account_concurrency_rollup.peak_concurrency, EXCLUDED.peak_concurrency),
		    sample_count = account_concurrency_rollup.sample_count + 1,
		    updated_at = NOW()`,
		accountID, bucketStart.UTC(), peak)
	return err
}

func (r *exclusiveUsageRepository) GetConcurrencyPeaks(ctx context.Context, accountIDs []int64, since time.Time) (map[int64]map[time.Time]int, error) {
	out := make(map[int64]map[time.Time]int, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT account_id, bucket_start, peak_concurrency
		FROM account_concurrency_rollup
		WHERE account_id = ANY($1) AND bucket_start >= $2
		ORDER BY account_id, bucket_start`, pq.Array(accountIDs), since)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var bucket time.Time
		var peak int
		if err := rows.Scan(&id, &bucket, &peak); err != nil {
			return nil, err
		}
		m := out[id]
		if m == nil {
			m = make(map[time.Time]int)
			out[id] = m
		}
		m[bucket.UTC()] = peak
	}
	return out, rows.Err()
}
