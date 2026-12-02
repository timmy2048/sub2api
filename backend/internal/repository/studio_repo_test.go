package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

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
		}).AddRow(
			"img_1", int64(7), "image", "generate", "perfume", "muse-image", "1:1", 0, "completed",
			"https://cdn.example/a.png", "muse/image/a.png", 0.008, nil, nil, "req_1",
			true, false, now.Add(time.Hour), now, now,
		))

	items, total, err := repo.ListByUser(context.Background(), 7, 24, 0)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	require.Equal(t, "img_1", items[0].ID)
	require.Equal(t, service.StudioKindImage, items[0].Kind)
	require.NoError(t, mock.ExpectationsWereMet())
}
