package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func init() {
	gin.SetMode(gin.TestMode)
}

type studioBackendFake struct {
	cfg   service.StudioPublicConfig
	items []*service.StudioCreation
	total int64
}

func (f studioBackendFake) PublicConfig(context.Context) (service.StudioPublicConfig, error) {
	return f.cfg, nil
}

func (f studioBackendFake) GenerateImage(context.Context, int64, map[string]any) (*service.StudioCreation, error) {
	return nil, &service.StudioRequestError{Status: http.StatusPaymentRequired, Code: service.StudioCodeInsufficientBalance, Message: "Insufficient balance"}
}

func (f studioBackendFake) CreateVideo(context.Context, int64, map[string]any) (*service.StudioCreation, error) {
	return nil, nil
}

func (f studioBackendFake) RefreshVideo(context.Context, int64, string) (*service.StudioCreation, error) {
	return nil, &service.StudioRequestError{Status: http.StatusNotFound, Code: service.StudioCodeNotFound, Message: "video not found"}
}

func (f studioBackendFake) List(context.Context, int64, int, int) ([]*service.StudioCreation, int64, error) {
	return f.items, f.total, nil
}

func TestStudioConfigIsPublic(t *testing.T) {
	handler := newStudioHandler(studioBackendFake{cfg: service.StudioPublicConfig{
		Enabled: true, ImagePrice: 0.008, VideoPrice: 0.15, Currency: "USD", RetentionHours: 12, MaxVideoDuration: 10,
	}})
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/studio/config", nil)
	handler.Config(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.EqualValues(t, 0, body["code"])
	data := body["data"].(map[string]any)
	require.Equal(t, true, data["enabled"])
	require.Equal(t, 0.008, data["image_price"])
	require.Equal(t, 0.15, data["video_price"])
	require.Equal(t, "USD", data["currency"])
	require.EqualValues(t, 12, data["retention_hours"])
	require.EqualValues(t, 10, data["max_video_duration"])
	raw := recorder.Body.String()
	require.NotContains(t, raw, "api_key")
	require.NotContains(t, raw, "base_url")
	require.NotContains(t, raw, "account_id")
}

func TestStudioAuthenticatedRoutesRejectAnonymous(t *testing.T) {
	handler := newStudioHandler(studioBackendFake{})
	cases := []struct {
		name   string
		method string
		path   string
		call   func(*StudioHandler, *gin.Context)
	}{
		{name: "images", method: http.MethodPost, path: "/api/v1/studio/images", call: func(h *StudioHandler, c *gin.Context) { h.Images(c) }},
		{name: "videos", method: http.MethodPost, path: "/api/v1/studio/videos", call: func(h *StudioHandler, c *gin.Context) { h.Videos(c) }},
		{name: "video status", method: http.MethodGet, path: "/api/v1/studio/videos/vid_1", call: func(h *StudioHandler, c *gin.Context) { h.Video(c) }},
		{name: "creations", method: http.MethodGet, path: "/api/v1/studio/creations", call: func(h *StudioHandler, c *gin.Context) { h.Creations(c) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(`{"prompt":"x"}`))
			ctx.Request.Header.Set("Content-Type", "application/json")
			tc.call(handler, ctx)
			require.Equal(t, http.StatusUnauthorized, recorder.Code)
		})
	}
}

func TestStudioInsufficientBalanceCode(t *testing.T) {
	handler := newStudioHandler(studioBackendFake{})
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/v1/studio/images", bytes.NewBufferString(`{"prompt":"perfume"}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 9})
	handler.Images(ctx)
	require.Equal(t, http.StatusPaymentRequired, recorder.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Equal(t, "INSUFFICIENT_BALANCE", body["reason"])
	require.Equal(t, "Insufficient balance", body["message"])
}

func TestStudioCreationsListing(t *testing.T) {
	now := time.Now()
	past := now.Add(-2 * time.Hour)
	future := now.Add(2 * time.Hour)
	handler := newStudioHandler(studioBackendFake{
		total: 2,
		items: []*service.StudioCreation{
			{ID: "img_new", UserID: 4, Kind: "image", Mode: "generate", Prompt: "new", Model: "muse-image", AspectRatio: "1:1", Status: "completed", MediaURL: "https://cdn.example/new.png", Cost: 0.008, CreatedAt: now, ExpiresAt: &future},
			{ID: "img_old", UserID: 4, Kind: "image", Mode: "generate", Prompt: "old", Model: "muse-image", AspectRatio: "1:1", Status: "completed", MediaURL: "https://cdn.example/old.png", Cost: 0.008, CreatedAt: now.Add(-time.Hour), ExpiresAt: &past},
		},
	})
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/studio/creations", nil)
	ctx.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 4})
	handler.Creations(ctx)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var body struct {
		Data struct {
			Items []service.StudioCreationPublic `json:"items"`
			Total int64                          `json:"total"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Equal(t, int64(2), body.Data.Total)
	require.Equal(t, "img_new", body.Data.Items[0].ID)
	require.False(t, body.Data.Items[0].Expired)
	require.Equal(t, "https://cdn.example/new.png", body.Data.Items[0].MediaURL)
	require.True(t, body.Data.Items[1].Expired)
	require.Empty(t, body.Data.Items[1].MediaURL)
	require.Equal(t, "expired", body.Data.Items[1].Status)
}
