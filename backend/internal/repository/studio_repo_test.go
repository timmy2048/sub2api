package repository

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestStudioCharacterRepoScopesByUser(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := NewStudioRepository(db)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	profile := &service.StudioCharacter{
		ID: "char_1", Name: "阿棠", AgeRange: "28-32",
		Expressions: []string{"calm"}, Clothing: []string{"cardigan set"},
		CreatedAt: now, UpdatedAt: now,
	}
	raw, err := json.Marshal(profile)
	require.NoError(t, err)

	// Upsert stores the validated profile JSON under the caller's user id.
	mock.ExpectExec("INSERT INTO studio_characters").
		WithArgs("char_1", int64(7), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, repo.UpsertCharacter(context.Background(), 7, profile))

	// Get by the owning user finds it; another user gets nothing.
	mock.ExpectQuery("SELECT data FROM studio_characters WHERE user_id=\\$1 AND id=\\$2").
		WithArgs(int64(7), "char_1").
		WillReturnRows(sqlmock.NewRows([]string{"data"}).AddRow(raw))
	found, err := repo.GetCharacter(context.Background(), 7, "char_1")
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Equal(t, "阿棠", found.Name)

	mock.ExpectQuery("SELECT data FROM studio_characters WHERE user_id=\\$1 AND id=\\$2").
		WithArgs(int64(8), "char_1").
		WillReturnRows(sqlmock.NewRows([]string{"data"}))
	found, err = repo.GetCharacter(context.Background(), 8, "char_1")
	require.NoError(t, err)
	require.Nil(t, found)

	// List only returns the caller's rows.
	mock.ExpectQuery("SELECT data FROM studio_characters WHERE user_id=\\$1").
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"data"}).AddRow(raw))
	items, err := repo.ListCharacters(context.Background(), 7)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, "char_1", items[0].ID)

	// Delete removes the row for the owner only.
	mock.ExpectExec("DELETE FROM studio_characters WHERE user_id=\\$1 AND id=\\$2").
		WithArgs(int64(7), "char_1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	deleted, err := repo.DeleteCharacter(context.Background(), 7, "char_1")
	require.NoError(t, err)
	require.True(t, deleted)

	mock.ExpectExec("DELETE FROM studio_characters WHERE user_id=\\$1 AND id=\\$2").
		WithArgs(int64(8), "char_1").
		WillReturnResult(sqlmock.NewResult(0, 0))
	deleted, err = repo.DeleteCharacter(context.Background(), 8, "char_1")
	require.NoError(t, err)
	require.False(t, deleted)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestStudioListOrdersNewestFirst(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := NewStudioRepository(db)
	now := time.Now().UTC()
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM studio_creations").
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))
	mock.ExpectQuery("ORDER BY created_at DESC").
		WithArgs(int64(7), 24, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "kind", "mode", "prompt", "model", "aspect_ratio", "duration", "status",
			"media_url", "r2_key", "cost", "error_message", "muse_task_id", "request_id",
			"charged", "refunded", "expires_at", "created_at", "updated_at",
			"reference_image_url", "reference_r2_key",
		}).AddRow(
			"img_1", int64(7), "image", "generate", "perfume", "muse-image", "1:1", 0, "completed",
			"https://cdn.example/a.png", "muse/image/a.png", 0.008, nil, nil, "req_1",
			true, false, now.Add(time.Hour), now, now, nil, nil,
		))

	items, total, err := repo.ListByUser(context.Background(), 7, 24, 0)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	require.Equal(t, "img_1", items[0].ID)
	require.Equal(t, service.StudioKindImage, items[0].Kind)
	require.NoError(t, mock.ExpectationsWereMet())
}
