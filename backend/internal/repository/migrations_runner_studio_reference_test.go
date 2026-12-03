package repository

import (
	"context"
	"database/sql"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

const studioReferenceMigration = "259_studio_creations_reference.sql"

// TestApplyMigrationsFS_StudioReferenceColumns applies the real migration
// file through the runner against a mock DB, proving the runner picks the
// file up and executes both ALTERs in one transaction. The statements are
// additionally verified against the live schema in a rolled-back
// transaction before deploy (see the PR description).
func TestApplyMigrationsFS_StudioReferenceColumns(t *testing.T) {
	contentBytes, err := os.ReadFile("../../migrations/" + studioReferenceMigration)
	require.NoError(t, err)
	content := strings.TrimSpace(string(contentBytes))
	require.Contains(t, content, "ADD COLUMN IF NOT EXISTS reference_image_url TEXT")
	require.Contains(t, content, "ADD COLUMN IF NOT EXISTS reference_r2_key TEXT")

	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	prepareMigrationsBootstrapExpectations(mock)
	mock.ExpectQuery("SELECT checksum FROM schema_migrations WHERE filename = \\$1").
		WithArgs(studioReferenceMigration).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(content)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("INSERT INTO schema_migrations \\(filename, checksum\\) VALUES \\(\\$1, \\$2\\)").
		WithArgs(studioReferenceMigration, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	mock.ExpectExec("SELECT pg_advisory_unlock\\(\\$1\\)").
		WithArgs(migrationsAdvisoryLockID).
		WillReturnResult(sqlmock.NewResult(0, 1))

	fsys := fstest.MapFS{
		studioReferenceMigration: &fstest.MapFile{Data: contentBytes},
	}

	err = applyMigrationsFS(context.Background(), db, fsys)
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
