package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestMuseRuntimeEnvBaseURLBeatsConfigFallback(t *testing.T) {
	t.Setenv("MUSE_ENGINE_BASE_URL", "http://muse2api:18610")
	t.Setenv("MUSE2API_BASE_URL", "")
	svc := NewMuseSettingsService(nil, nil, config.MuseConfig{BaseURL: "http://127.0.0.1:18610"}, nil)
	require.Equal(t, "http://muse2api:18610", svc.Runtime(context.Background()).BaseURL)

	view, err := svc.Get(context.Background())
	require.NoError(t, err)
	require.Equal(t, "http://muse2api:18610", view.BaseURL)
}

func TestMuseRuntimeLoopbackOnlyAsLastResort(t *testing.T) {
	t.Setenv("MUSE_ENGINE_BASE_URL", "")
	t.Setenv("MUSE2API_BASE_URL", "")
	svc := NewMuseSettingsService(nil, nil, config.MuseConfig{}, nil)
	require.Equal(t, "http://127.0.0.1:18610", svc.Runtime(context.Background()).BaseURL)
}

func TestParseMuseSessionNetscapeCookieFile(t *testing.T) {
	raw := "# Netscape HTTP Cookie File\n" +
		"# https://curl.se/docs/http-cookies.html\n" +
		".meta.ai\tTRUE\t/\tTRUE\t1809095377\thatch_sess\tsess-value\n" +
		"#HttpOnly_.meta.ai\tTRUE\t/\tTRUE\t1790312800\thatch_vml\tvml-value\n" +
		".meta.ai\tTRUE\t/\tFALSE\t0\tsession_only\tno-expiry\n"
	imported, err := ParseMuseSession(raw)
	require.NoError(t, err)
	require.Equal(t, "sess-value", imported.Cookies["hatch_sess"])
	require.Equal(t, "vml-value", imported.Cookies["hatch_vml"])
	require.Equal(t, "no-expiry", imported.Cookies["session_only"])
	require.Equal(t, int64(1809095377), imported.Expires["hatch_sess"])
	require.Equal(t, int64(1790312800), imported.Expires["hatch_vml"])
	_, hasSessionExpiry := imported.Expires["session_only"]
	require.False(t, hasSessionExpiry)
	require.Contains(t, imported.CookieHeader, "hatch_sess=sess-value")
	require.Empty(t, imported.EssentialMiss)

	creds, err := NormalizeMuseCredentials(map[string]any{"muse_session": raw})
	require.NoError(t, err)
	require.Equal(t, "sess-value", creds["cookies"].(map[string]string)["hatch_sess"])
}

func TestParseMuseSessionRejectsUnparseableText(t *testing.T) {
	_, err := ParseMuseSession("# Netscape HTTP Cookie File\n# no cookies here\n")
	require.Error(t, err)
	_, err = ParseMuseSession("not-a-cookie")
	require.Error(t, err)
}

type museRollbackRepoStub struct {
	AccountRepository
	deleteErr    error
	deleted      []int64
	unschedulable []int64
	errored      []int64
}

func (s *museRollbackRepoStub) Delete(_ context.Context, id int64) error {
	s.deleted = append(s.deleted, id)
	return s.deleteErr
}

func (s *museRollbackRepoStub) SetSchedulable(_ context.Context, id int64, schedulable bool) error {
	if !schedulable {
		s.unschedulable = append(s.unschedulable, id)
	}
	return nil
}

func (s *museRollbackRepoStub) SetError(_ context.Context, id int64, _ string) error {
	s.errored = append(s.errored, id)
	return nil
}

func TestRollbackMuseAccountCreateDeletesRow(t *testing.T) {
	repo := &museRollbackRepoStub{}
	rollbackMuseAccountCreate(context.Background(), repo, 42)
	require.Equal(t, []int64{42}, repo.deleted)
	require.Empty(t, repo.unschedulable)
	require.Empty(t, repo.errored)
}

func TestRollbackMuseAccountCreateParksRowWhenDeleteFails(t *testing.T) {
	repo := &museRollbackRepoStub{deleteErr: errors.New("db down")}
	rollbackMuseAccountCreate(context.Background(), repo, 42)
	require.Equal(t, []int64{42}, repo.deleted)
	require.Equal(t, []int64{42}, repo.unschedulable)
	require.Equal(t, []int64{42}, repo.errored)
}
