package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

// museTaskStoreFake is an in-memory MuseTaskStore for refresh tests.
type museTaskStoreFake struct {
	tasks   map[string]*MuseMediaTask
	updates []*MuseMediaTask
}

func (f *museTaskStoreFake) Create(_ context.Context, task *MuseMediaTask) error {
	if f.tasks == nil {
		f.tasks = map[string]*MuseMediaTask{}
	}
	f.tasks[task.ID] = task
	return nil
}

func (f *museTaskStoreFake) Get(_ context.Context, id string) (*MuseMediaTask, error) {
	return f.tasks[id], nil
}

func (f *museTaskStoreFake) Update(_ context.Context, task *MuseMediaTask) error {
	if f.tasks == nil {
		f.tasks = map[string]*MuseMediaTask{}
	}
	f.tasks[task.ID] = task
	f.updates = append(f.updates, task)
	return nil
}

func (f *museTaskStoreFake) MarkRefunded(_ context.Context, id string) (bool, error) {
	task := f.tasks[id]
	if task == nil || !task.Charged || task.Refunded {
		return false, nil
	}
	task.Refunded = true
	return true, nil
}

func (f *museTaskStoreFake) ListPollable(_ context.Context, _ int) ([]*MuseMediaTask, error) {
	return nil, nil
}

func (f *museTaskStoreFake) ListExpired(_ context.Context, _ time.Time, _ int) ([]*MuseMediaTask, error) {
	return nil, nil
}

func TestMuseMediaRefreshVideoUpstreamGoneFailsTask(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/videos/task_gone", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"detail":"task not found"}`))
	}))
	defer srv.Close()

	settings := NewMuseSettingsService(nil, nil, config.MuseConfig{BaseURL: srv.URL, APIKey: "test-key"}, nil)
	tasks := &museTaskStoreFake{tasks: map[string]*MuseMediaTask{}}
	svc := NewMuseMediaService(settings, nil, nil, nil, nil, nil, nil, tasks, nil)
	task := &MuseMediaTask{
		ID: "vid_test", UserID: 7, Kind: StudioKindVideo, Model: MuseModelVideo,
		Status: MuseTaskInProgress, UpstreamTaskID: "task_gone", PriceUSD: 0.15,
	}

	// A 404 means the upstream task expired or never existed: it can never
	// complete, so the refresh fails it instead of polling it forever.
	out, err := svc.RefreshVideo(context.Background(), task)
	require.NoError(t, err)
	require.Equal(t, MuseTaskFailed, out.Status)
	require.NotEmpty(t, out.Error)
	require.Len(t, tasks.updates, 1)

	// A second refresh sees the terminal status and does not call upstream
	// again (no more updates).
	out2, err := svc.RefreshVideo(context.Background(), task)
	require.NoError(t, err)
	require.Equal(t, MuseTaskFailed, out2.Status)
	require.Len(t, tasks.updates, 1)
}

func TestMuseMediaRefreshVideoTransientErrorKeepsPending(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"detail":"upstream error"}`))
	}))
	defer srv.Close()

	settings := NewMuseSettingsService(nil, nil, config.MuseConfig{BaseURL: srv.URL, APIKey: "test-key"}, nil)
	tasks := &museTaskStoreFake{tasks: map[string]*MuseMediaTask{}}
	svc := NewMuseMediaService(settings, nil, nil, nil, nil, nil, nil, tasks, nil)
	task := &MuseMediaTask{
		ID: "vid_test", UserID: 7, Kind: StudioKindVideo, Model: MuseModelVideo,
		Status: MuseTaskInProgress, UpstreamTaskID: "task_gone", PriceUSD: 0.15,
	}

	// A 5xx is transient: the task stays pending, nothing is persisted as
	// failed, and the next refresh retries.
	_, err := svc.RefreshVideo(context.Background(), task)
	require.Error(t, err)
	require.Equal(t, MuseTaskInProgress, task.Status)
	require.Empty(t, tasks.updates)
}
