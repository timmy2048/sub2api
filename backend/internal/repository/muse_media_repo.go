package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type museMediaRepository struct {
	db *sql.DB
}

func NewMuseMediaRepository(db *sql.DB) service.MuseTaskStore {
	return &museMediaRepository{db: db}
}

func (r *museMediaRepository) Create(ctx context.Context, task *service.MuseMediaTask) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO muse_media_tasks (
			id, user_id, api_key_id, account_id, group_id, kind, model, prompt, status, progress,
			upstream_task_id, r2_key, public_url, bytes, error, price_usd, charged, refunded, request_id,
			expires_at, created_at, updated_at, completed_at,
			muse_conversation, muse_turn, muse_output, duration_ms, attribution_verdict
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,
			$11,$12,$13,$14,$15,$16,$17,$18,$19,
			$20,$21,$22,$23,
			$24,$25,$26,$27,$28
		)`,
		task.ID, task.UserID, task.APIKeyID, museNullInt(task.AccountID), task.GroupID, task.Kind, task.Model, task.Prompt, task.Status, task.Progress,
		museNullString(task.UpstreamTaskID), museNullString(task.R2Key), museNullString(task.PublicURL), task.Bytes, museNullString(task.Error), task.PriceUSD, task.Charged, task.Refunded, museNullString(task.RequestID),
		task.ExpiresAt, task.CreatedAt, task.UpdatedAt, task.CompletedAt,
		museNullString(task.MuseConversation), museNullString(task.MuseTurn), museNullString(task.MuseOutput), task.DurationMS, museNullString(task.AttributionVerdict),
	)
	return err
}

func (r *museMediaRepository) Get(ctx context.Context, id string) (*service.MuseMediaTask, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, api_key_id, account_id, group_id, kind, model, prompt, status, progress,
		       upstream_task_id, r2_key, public_url, bytes, error, price_usd, charged, refunded, request_id,
		       expires_at, created_at, updated_at, completed_at,
		       muse_conversation, muse_turn, muse_output, duration_ms, attribution_verdict
		FROM muse_media_tasks WHERE id = $1`, id)
	return scanMuseTask(row)
}

func (r *museMediaRepository) Update(ctx context.Context, task *service.MuseMediaTask) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE muse_media_tasks SET
			status=$2, progress=$3, upstream_task_id=$4, r2_key=$5, public_url=$6, bytes=$7, error=$8,
			charged=$9, refunded=$10, expires_at=$11, updated_at=$12, completed_at=$13,
			muse_conversation=$14, muse_turn=$15, muse_output=$16, duration_ms=$17, attribution_verdict=$18
		WHERE id=$1`,
		task.ID, task.Status, task.Progress, museNullString(task.UpstreamTaskID), museNullString(task.R2Key), museNullString(task.PublicURL), task.Bytes, museNullString(task.Error),
		task.Charged, task.Refunded, task.ExpiresAt, time.Now(), task.CompletedAt,
		museNullString(task.MuseConversation), museNullString(task.MuseTurn), museNullString(task.MuseOutput), task.DurationMS, museNullString(task.AttributionVerdict),
	)
	return err
}

func (r *museMediaRepository) MarkRefunded(ctx context.Context, id string) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
		UPDATE muse_media_tasks SET refunded = TRUE, updated_at = NOW()
		WHERE id = $1 AND charged = TRUE AND refunded = FALSE`, id)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

func (r *museMediaRepository) ListPollable(ctx context.Context, limit int) ([]*service.MuseMediaTask, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, api_key_id, account_id, group_id, kind, model, prompt, status, progress,
		       upstream_task_id, r2_key, public_url, bytes, error, price_usd, charged, refunded, request_id,
		       expires_at, created_at, updated_at, completed_at,
		       muse_conversation, muse_turn, muse_output, duration_ms, attribution_verdict
		FROM muse_media_tasks
		WHERE status IN ('queued', 'in_progress')
		ORDER BY created_at ASC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMuseTasks(rows)
}

func (r *museMediaRepository) ListExpired(ctx context.Context, now time.Time, limit int) ([]*service.MuseMediaTask, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, api_key_id, account_id, group_id, kind, model, prompt, status, progress,
		       upstream_task_id, r2_key, public_url, bytes, error, price_usd, charged, refunded, request_id,
		       expires_at, created_at, updated_at, completed_at,
		       muse_conversation, muse_turn, muse_output, duration_ms, attribution_verdict
		FROM muse_media_tasks
		WHERE expires_at IS NOT NULL AND expires_at < $1 AND status = 'completed'
		ORDER BY expires_at ASC
		LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMuseTasks(rows)
}

type museScanner interface {
	Scan(dest ...any) error
}

func scanMuseTask(row museScanner) (*service.MuseMediaTask, error) {
	var task service.MuseMediaTask
	var accountID sql.NullInt64
	var groupID sql.NullInt64
	var upstream, r2Key, publicURL, errText, requestID sql.NullString
	var conversation, turn, output, verdict sql.NullString
	var durationMS sql.NullInt64
	var expires, completed sql.NullTime
	if err := row.Scan(
		&task.ID, &task.UserID, &task.APIKeyID, &accountID, &groupID, &task.Kind, &task.Model, &task.Prompt, &task.Status, &task.Progress,
		&upstream, &r2Key, &publicURL, &task.Bytes, &errText, &task.PriceUSD, &task.Charged, &task.Refunded, &requestID,
		&expires, &task.CreatedAt, &task.UpdatedAt, &completed,
		&conversation, &turn, &output, &durationMS, &verdict,
	); err != nil {
		return nil, err
	}
	if accountID.Valid {
		task.AccountID = accountID.Int64
	}
	if groupID.Valid {
		task.GroupID = &groupID.Int64
	}
	task.UpstreamTaskID = upstream.String
	task.R2Key = r2Key.String
	task.PublicURL = publicURL.String
	task.Error = errText.String
	task.RequestID = requestID.String
	task.MuseConversation = conversation.String
	task.MuseTurn = turn.String
	task.MuseOutput = output.String
	task.DurationMS = durationMS.Int64
	task.AttributionVerdict = verdict.String
	if expires.Valid {
		task.ExpiresAt = &expires.Time
	}
	if completed.Valid {
		task.CompletedAt = &completed.Time
	}
	return &task, nil
}

func scanMuseTasks(rows *sql.Rows) ([]*service.MuseMediaTask, error) {
	var out []*service.MuseMediaTask
	for rows.Next() {
		task, err := scanMuseTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, task)
	}
	return out, rows.Err()
}

func museNullInt(value int64) any {
	if value == 0 {
		return nil
	}
	return value
}

func museNullString(value string) any {
	if value == "" {
		return nil
	}
	return value
}
