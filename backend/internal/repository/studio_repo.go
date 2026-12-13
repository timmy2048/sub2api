package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type studioRepository struct {
	db *sql.DB
}

func NewStudioRepository(db *sql.DB) service.StudioCreationStore {
	return &studioRepository{db: db}
}

func (r *studioRepository) Create(ctx context.Context, item *service.StudioCreation) error {
	if r == nil || r.db == nil || item == nil {
		return errors.New("studio store is not configured")
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO studio_creations (
			id, user_id, kind, mode, prompt, model, aspect_ratio, duration, status,
			media_url, r2_key, cost, error_message, muse_task_id, request_id,
			charged, refunded, expires_at, created_at, updated_at,
			reference_image_url, reference_r2_key
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,
			$10,$11,$12,$13,$14,$15,
			$16,$17,$18,$19,$20,
			$21,$22
		)`,
		item.ID, item.UserID, item.Kind, item.Mode, item.Prompt, item.Model, studioNullString(item.AspectRatio), studioNullInt(item.Duration), item.Status,
		studioNullString(item.MediaURL), studioNullString(item.R2Key), item.Cost, studioNullString(item.ErrorMessage), studioNullString(item.MuseTaskID), studioNullString(item.RequestID),
		item.Charged, item.Refunded, item.ExpiresAt, item.CreatedAt, item.UpdatedAt,
		studioNullString(item.ReferenceImageURL), studioNullString(item.ReferenceR2Key),
	)
	return err
}

func (r *studioRepository) Update(ctx context.Context, item *service.StudioCreation) error {
	if r == nil || r.db == nil || item == nil {
		return errors.New("studio store is not configured")
	}
	_, err := r.db.ExecContext(ctx, `
		UPDATE studio_creations SET
			status=$3, media_url=$4, r2_key=$5, error_message=$6, charged=$7, refunded=$8,
			expires_at=$9, updated_at=$10, reference_image_url=$11, reference_r2_key=$12
		WHERE id=$1 AND user_id=$2`,
		item.ID, item.UserID, item.Status, studioNullString(item.MediaURL), studioNullString(item.R2Key), studioNullString(item.ErrorMessage),
		item.Charged, item.Refunded, item.ExpiresAt, time.Now(),
		studioNullString(item.ReferenceImageURL), studioNullString(item.ReferenceR2Key),
	)
	return err
}

func (r *studioRepository) GetByUser(ctx context.Context, userID int64, id string) (*service.StudioCreation, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("studio store is not configured")
	}
	row := r.db.QueryRowContext(ctx, studioSelect+` WHERE id=$1 AND user_id=$2`, id, userID)
	item, err := scanStudioCreation(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return item, err
}

func (r *studioRepository) ListPendingVideos(ctx context.Context, limit int) ([]*service.StudioCreation, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("studio store is not configured")
	}
	if limit <= 0 {
		limit = 20
	}
	rows, err := r.db.QueryContext(ctx, studioSelect+` WHERE kind='video' AND status IN ('queued','in_progress') ORDER BY created_at ASC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanStudioCreations(rows)
}

func (r *studioRepository) ListPendingImages(ctx context.Context, limit int) ([]*service.StudioCreation, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("studio store is not configured")
	}
	if limit <= 0 {
		limit = 20
	}
	rows, err := r.db.QueryContext(ctx, studioSelect+` WHERE kind='image' AND status IN ('queued','in_progress') ORDER BY created_at ASC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanStudioCreations(rows)
}

func (r *studioRepository) ListByUser(ctx context.Context, userID int64, limit, offset int) ([]*service.StudioCreation, int64, error) {
	if r == nil || r.db == nil {
		return nil, 0, errors.New("studio store is not configured")
	}
	if limit <= 0 {
		limit = 24
	}
	if offset < 0 {
		offset = 0
	}
	var total int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM studio_creations WHERE user_id=$1`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.QueryContext(ctx, studioSelect+` WHERE user_id=$1 ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items, err := scanStudioCreations(rows)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

const studioSelect = `
	SELECT id, user_id, kind, mode, prompt, model, aspect_ratio, duration, status,
	       media_url, r2_key, cost, error_message, muse_task_id, request_id,
	       charged, refunded, expires_at, created_at, updated_at,
	       reference_image_url, reference_r2_key
	FROM studio_creations`

func scanStudioCreations(rows *sql.Rows) ([]*service.StudioCreation, error) {
	var items []*service.StudioCreation
	for rows.Next() {
		item, err := scanStudioCreation(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

type studioScanner interface {
	Scan(dest ...any) error
}

func scanStudioCreation(row studioScanner) (*service.StudioCreation, error) {
	var item service.StudioCreation
	var ratio, media, r2Key, errText, taskID, requestID, refURL, refR2Key sql.NullString
	var duration sql.NullInt64
	var expires sql.NullTime
	if err := row.Scan(
		&item.ID, &item.UserID, &item.Kind, &item.Mode, &item.Prompt, &item.Model, &ratio, &duration, &item.Status,
		&media, &r2Key, &item.Cost, &errText, &taskID, &requestID,
		&item.Charged, &item.Refunded, &expires, &item.CreatedAt, &item.UpdatedAt,
		&refURL, &refR2Key,
	); err != nil {
		return nil, err
	}
	item.AspectRatio = ratio.String
	item.MediaURL = media.String
	item.R2Key = r2Key.String
	item.ErrorMessage = errText.String
	item.MuseTaskID = taskID.String
	item.RequestID = requestID.String
	item.ReferenceImageURL = refURL.String
	item.ReferenceR2Key = refR2Key.String
	if duration.Valid {
		item.Duration = int(duration.Int64)
	}
	if expires.Valid {
		t := expires.Time
		item.ExpiresAt = &t
	}
	return &item, nil
}

func studioNullString(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

func studioNullInt(value int) sql.NullInt64 {
	if value == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(value), Valid: true}
}

// Character profiles live in studio_characters: one row per profile per
// user, the validated profile JSON in `data`. Every query is scoped by
// user_id, so a caller can only ever touch their own rows.

func (r *studioRepository) ListCharacters(ctx context.Context, userID int64) ([]*service.StudioCharacter, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("studio store is not configured")
	}
	rows, err := r.db.QueryContext(ctx, `SELECT data FROM studio_characters WHERE user_id=$1 ORDER BY updated_at DESC, id ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []*service.StudioCharacter{}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var item service.StudioCharacter
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil, err
		}
		items = append(items, &item)
	}
	return items, rows.Err()
}

func (r *studioRepository) GetCharacter(ctx context.Context, userID int64, id string) (*service.StudioCharacter, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("studio store is not configured")
	}
	var raw []byte
	err := r.db.QueryRowContext(ctx, `SELECT data FROM studio_characters WHERE user_id=$1 AND id=$2`, userID, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var item service.StudioCharacter
	if err := json.Unmarshal(raw, &item); err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *studioRepository) UpsertCharacter(ctx context.Context, userID int64, item *service.StudioCharacter) error {
	if r == nil || r.db == nil || item == nil {
		return errors.New("studio store is not configured")
	}
	raw, err := json.Marshal(item)
	if err != nil {
		return err
	}
	createdAt, cerr := time.Parse(time.RFC3339Nano, item.CreatedAt)
	if cerr != nil {
		createdAt = time.Now()
	}
	updatedAt, uerr := time.Parse(time.RFC3339Nano, item.UpdatedAt)
	if uerr != nil {
		updatedAt = time.Now()
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO studio_characters (id, user_id, data, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id, id) DO UPDATE SET data=EXCLUDED.data, updated_at=EXCLUDED.updated_at`,
		item.ID, userID, raw, createdAt, updatedAt,
	)
	return err
}

func (r *studioRepository) DeleteCharacter(ctx context.Context, userID int64, id string) (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("studio store is not configured")
	}
	res, err := r.db.ExecContext(ctx, `DELETE FROM studio_characters WHERE user_id=$1 AND id=$2`, userID, id)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

// Long-form chains live in studio_chains: one row per chain, the ordered
// per-segment state as JSONB. Every query is scoped by user_id.

func (r *studioRepository) CreateChain(ctx context.Context, chain *service.StudioChain) error {
	if r == nil || r.db == nil || chain == nil {
		return errors.New("studio store is not configured")
	}
	raw, err := json.Marshal(chain.Segments)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO studio_chains (id, user_id, character_id, segments, current_index, target_steps, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		chain.ID, chain.UserID, studioNullStringPtr(chain.CharacterID), raw,
		chain.CurrentIndex, chain.TargetSteps, chain.Status, chain.CreatedAt, chain.UpdatedAt,
	)
	return err
}

func (r *studioRepository) UpdateChain(ctx context.Context, chain *service.StudioChain) error {
	if r == nil || r.db == nil || chain == nil {
		return errors.New("studio store is not configured")
	}
	raw, err := json.Marshal(chain.Segments)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		UPDATE studio_chains SET
			character_id=$3, segments=$4, current_index=$5, target_steps=$6, status=$7, updated_at=$8
		WHERE id=$1 AND user_id=$2`,
		chain.ID, chain.UserID, studioNullStringPtr(chain.CharacterID), raw,
		chain.CurrentIndex, chain.TargetSteps, chain.Status, time.Now(),
	)
	return err
}

func (r *studioRepository) GetChainByUser(ctx context.Context, userID int64, id string) (*service.StudioChain, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("studio store is not configured")
	}
	row := r.db.QueryRowContext(ctx, studioChainSelect+` WHERE id=$1 AND user_id=$2`, id, userID)
	chain, err := scanStudioChain(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return chain, err
}

func (r *studioRepository) ListChainsByUser(ctx context.Context, userID int64, limit, offset int) ([]*service.StudioChain, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("studio store is not configured")
	}
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := r.db.QueryContext(ctx, studioChainSelect+` WHERE user_id=$1 ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanStudioChains(rows)
}

func (r *studioRepository) ListActiveChains(ctx context.Context, limit int) ([]*service.StudioChain, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("studio store is not configured")
	}
	if limit <= 0 {
		limit = 20
	}
	rows, err := r.db.QueryContext(ctx, studioChainSelect+` WHERE status='active' ORDER BY created_at ASC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanStudioChains(rows)
}

const studioChainSelect = `
	SELECT id, user_id, character_id, segments, current_index, target_steps, status,
	       created_at, updated_at
	FROM studio_chains`

func scanStudioChains(rows *sql.Rows) ([]*service.StudioChain, error) {
	var chains []*service.StudioChain
	for rows.Next() {
		chain, err := scanStudioChain(rows)
		if err != nil {
			return nil, err
		}
		chains = append(chains, chain)
	}
	return chains, rows.Err()
}

type studioChainScanner interface {
	Scan(dest ...any) error
}

func scanStudioChain(row studioChainScanner) (*service.StudioChain, error) {
	var chain service.StudioChain
	var characterID sql.NullString
	var raw []byte
	if err := row.Scan(
		&chain.ID, &chain.UserID, &characterID, &raw,
		&chain.CurrentIndex, &chain.TargetSteps, &chain.Status,
		&chain.CreatedAt, &chain.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if characterID.Valid && characterID.String != "" {
		value := characterID.String
		chain.CharacterID = &value
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &chain.Segments); err != nil {
			return nil, err
		}
	}
	if chain.Segments == nil {
		chain.Segments = []*service.StudioChainSegment{}
	}
	return &chain, nil
}

func studioNullStringPtr(value *string) sql.NullString {
	if value == nil || *value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: *value, Valid: true}
}
