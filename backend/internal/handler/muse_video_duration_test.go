package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestMuseCreateVideoDurationCap(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var mu sync.Mutex
	var engineBodies []map[string]any
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := map[string]any{}
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		engineBodies = append(engineBodies, body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"upstream-video"}`))
	}))
	t.Cleanup(engine.Close)

	repo := &museVideoAccountRepo{accounts: []service.Account{{
		ID:          44,
		Platform:    service.PlatformMeta,
		Type:        service.AccountTypeMuse,
		Status:      service.StatusActive,
		Schedulable: true,
	}}}
	settings := service.NewMuseSettingsService(nil, nil, config.MuseConfig{BaseURL: engine.URL, APIKey: "test-key"}, nil)
	media := service.NewMuseMediaService(settings, repo, nil, nil, nil, nil, nil, nil, nil)
	handler := NewMuseGatewayHandler(media)
	groupID := int64(7)
	apiKey := &service.APIKey{
		ID: 11, UserID: 22, GroupID: &groupID,
		Group: &service.Group{ID: groupID, Platform: service.PlatformMeta, RateMultiplier: 1},
	}

	allowed := []struct {
		name     string
		body     map[string]any
		form     map[string]string
		duration float64
	}{
		{name: "omitted duration defaults to 10", body: map[string]any{"prompt": "a cat", "model": "muse-video"}, duration: 10},
		{name: "duration 5", body: map[string]any{"prompt": "a cat", "model": "muse-video", "duration": 5}, duration: 5},
		{name: "duration 10", body: map[string]any{"prompt": "a cat", "model": "muse-video", "duration": 10}, duration: 10},
		{name: "string duration 5", body: map[string]any{"prompt": "a cat", "model": "muse-video", "duration": "5"}, duration: 5},
		{name: "multipart duration 10", form: map[string]string{"prompt": "a cat", "model": "muse-video", "duration": "10"}, duration: 10},
	}
	for _, tc := range allowed {
		t.Run(tc.name, func(t *testing.T) {
			beforeLookup := repo.lookups
			beforeEngine := engineCount(&mu, engineBodies)
			recorder := postMuseVideo(t, handler, apiKey, tc.body, tc.form)
			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
			require.Equal(t, beforeLookup+1, repo.lookups)
			mu.Lock()
			defer mu.Unlock()
			require.Len(t, engineBodies, beforeEngine+1)
			require.Equal(t, tc.duration, engineBodies[len(engineBodies)-1]["duration"])
		})
	}

	rejected := []struct {
		name string
		body map[string]any
		form map[string]string
	}{
		{name: "duration 11", body: map[string]any{"prompt": "a cat", "duration": 11}},
		{name: "duration 20", body: map[string]any{"prompt": "a cat", "duration": 20}},
		{name: "duration 0", body: map[string]any{"prompt": "a cat", "duration": 0}},
		{name: "duration -5", body: map[string]any{"prompt": "a cat", "duration": -5}},
		{name: "string duration 11", body: map[string]any{"prompt": "a cat", "duration": "11"}},
		{name: "multipart duration 20", form: map[string]string{"prompt": "a cat", "duration": "20"}},
		{name: "multipart duration 0", form: map[string]string{"prompt": "a cat", "duration": "0"}},
		{name: "multipart duration -5", form: map[string]string{"prompt": "a cat", "duration": "-5"}},
	}
	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			beforeLookup := repo.lookups
			beforeEngine := engineCount(&mu, engineBodies)
			recorder := postMuseVideo(t, handler, apiKey, tc.body, tc.form)
			require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
			var payload struct {
				Error struct {
					Message string `json:"message"`
					Type    string `json:"type"`
					Code    int    `json:"code"`
				} `json:"error"`
			}
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
			require.Equal(t, "duration must be between 1 and 10 seconds for muse-video", payload.Error.Message)
			require.Equal(t, "invalid_request_error", payload.Error.Type)
			require.Equal(t, http.StatusBadRequest, payload.Error.Code)
			require.Equal(t, beforeLookup, repo.lookups, "rejected duration must not select an account or charge")
			require.Equal(t, beforeEngine, engineCount(&mu, engineBodies), "rejected duration must not call the engine")
		})
	}
}

func engineCount(mu *sync.Mutex, bodies []map[string]any) int {
	mu.Lock()
	defer mu.Unlock()
	return len(bodies)
}

func postMuseVideo(t *testing.T, handler *MuseGatewayHandler, apiKey *service.APIKey, body map[string]any, form map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	contentType := "application/json"
	if form != nil {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		for key, value := range form {
			require.NoError(t, writer.WriteField(key, value))
		}
		require.NoError(t, writer.Close())
		reader = bytes.NewReader(buf.Bytes())
		contentType = writer.FormDataContentType()
	} else {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(raw)
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	req := httptest.NewRequest(http.MethodPost, "/v1/videos", reader)
	req.Header.Set("Content-Type", contentType)
	ctx.Request = req
	ctx.Set(string(middleware2.ContextKeyAPIKey), apiKey)
	handler.CreateVideo(ctx)
	return recorder
}

type museVideoAccountRepo struct {
	accounts []service.Account
	lookups  int
}

func (r *museVideoAccountRepo) ListSchedulableByGroupIDAndPlatform(context.Context, int64, string) ([]service.Account, error) {
	r.lookups++
	out := make([]service.Account, len(r.accounts))
	copy(out, r.accounts)
	return out, nil
}

func (r *museVideoAccountRepo) ListSchedulableByPlatform(context.Context, string) ([]service.Account, error) {
	r.lookups++
	out := make([]service.Account, len(r.accounts))
	copy(out, r.accounts)
	return out, nil
}

func (r *museVideoAccountRepo) Create(context.Context, *service.Account) error { return nil }
func (r *museVideoAccountRepo) GetByID(context.Context, int64) (*service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) GetByIDs(context.Context, []int64) ([]*service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) ExistsByID(context.Context, int64) (bool, error) { return false, nil }
func (r *museVideoAccountRepo) GetByCRSAccountID(context.Context, string) (*service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) FindByExtraField(context.Context, string, any) ([]service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) ListCRSAccountIDs(context.Context) (map[string]int64, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) Update(context.Context, *service.Account) error { return nil }
func (r *museVideoAccountRepo) Delete(context.Context, int64) error            { return nil }
func (r *museVideoAccountRepo) List(context.Context, pagination.PaginationParams) ([]service.Account, *pagination.PaginationResult, error) {
	return nil, nil, nil
}
func (r *museVideoAccountRepo) ListWithFilters(context.Context, pagination.PaginationParams, string, string, string, string, int64, string) ([]service.Account, *pagination.PaginationResult, error) {
	return nil, nil, nil
}
func (r *museVideoAccountRepo) ListAllWithFilters(context.Context, string, string, string, string, int64, string) ([]service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) ListByGroup(context.Context, int64) ([]service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) ListActive(context.Context) ([]service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) ListByPlatform(context.Context, string) ([]service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) UpdateLastUsed(context.Context, int64) error { return nil }
func (r *museVideoAccountRepo) BatchUpdateLastUsed(context.Context, map[int64]time.Time) error {
	return nil
}
func (r *museVideoAccountRepo) SetError(context.Context, int64, string) error { return nil }
func (r *museVideoAccountRepo) ClearError(context.Context, int64) error       { return nil }
func (r *museVideoAccountRepo) SetSchedulable(context.Context, int64, bool) error {
	return nil
}
func (r *museVideoAccountRepo) AutoPauseExpiredAccounts(context.Context, time.Time) (int64, error) {
	return 0, nil
}
func (r *museVideoAccountRepo) BindGroups(context.Context, int64, []int64) error { return nil }
func (r *museVideoAccountRepo) ListSchedulable(context.Context) ([]service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) ListSchedulableByGroupID(context.Context, int64) ([]service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) ListSchedulableByPlatforms(context.Context, []string) ([]service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) ListSchedulableByGroupIDAndPlatforms(context.Context, int64, []string) ([]service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) ListSchedulableUngroupedByPlatform(context.Context, string) ([]service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) ListSchedulableUngroupedByPlatforms(context.Context, []string) ([]service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) ListModelAvailabilityCandidates(context.Context, *int64, []string, bool) ([]service.Account, error) {
	return nil, nil
}
func (r *museVideoAccountRepo) SetRateLimited(context.Context, int64, time.Time) error { return nil }
func (r *museVideoAccountRepo) SetModelRateLimit(context.Context, int64, string, time.Time, ...string) error {
	return nil
}
func (r *museVideoAccountRepo) SetOverloaded(context.Context, int64, time.Time) error { return nil }
func (r *museVideoAccountRepo) SetTempUnschedulable(context.Context, int64, time.Time, string) error {
	return nil
}
func (r *museVideoAccountRepo) ClearTempUnschedulable(context.Context, int64) error { return nil }
func (r *museVideoAccountRepo) ClearRateLimit(context.Context, int64) error         { return nil }
func (r *museVideoAccountRepo) ClearAntigravityQuotaScopes(context.Context, int64) error {
	return nil
}
func (r *museVideoAccountRepo) ClearModelRateLimits(context.Context, int64) error { return nil }
func (r *museVideoAccountRepo) ClearModelRateLimit(context.Context, int64, string) error {
	return nil
}
func (r *museVideoAccountRepo) UpdateSessionWindow(context.Context, int64, *time.Time, *time.Time, string) error {
	return nil
}
func (r *museVideoAccountRepo) UpdateSessionWindowEnd(context.Context, int64, time.Time) error {
	return nil
}
func (r *museVideoAccountRepo) UpdateExtra(context.Context, int64, map[string]any) error { return nil }
func (r *museVideoAccountRepo) BulkUpdate(context.Context, []int64, service.AccountBulkUpdate) (int64, error) {
	return 0, nil
}
func (r *museVideoAccountRepo) IncrementQuotaUsed(context.Context, int64, float64) error { return nil }
func (r *museVideoAccountRepo) ResetQuotaUsedAndClearRateLimitCooldown(context.Context, int64) error {
	return nil
}
func (r *museVideoAccountRepo) RevertProxyFallback(context.Context, int64) error { return nil }
func (r *museVideoAccountRepo) ListShadowsByParent(context.Context, int64) ([]*service.Account, error) {
	return nil, nil
}
