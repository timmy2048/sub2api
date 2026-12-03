package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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
	cfg             service.StudioPublicConfig
	items           []*service.StudioCreation
	total           int64
	characters      map[string]*service.StudioCharacter
	characterOwners map[string]int64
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

func (f studioBackendFake) ListCharacters(_ context.Context, userID int64) ([]*service.StudioCharacter, error) {
	items := []*service.StudioCharacter{}
	for id, item := range f.characters {
		if f.characterOwners == nil || f.characterOwners[id] == userID {
			items = append(items, item)
		}
	}
	return items, nil
}

func (f studioBackendFake) CreateCharacter(_ context.Context, userID int64, item *service.StudioCharacter) (*service.StudioCharacter, error) {
	if item == nil || strings.TrimSpace(item.Name) == "" {
		return nil, &service.StudioRequestError{Status: http.StatusBadRequest, Code: service.StudioCodeInvalidRequest, Message: "character name is required"}
	}
	if f.characters != nil {
		if _, exists := f.characters[item.ID]; exists {
			return nil, &service.StudioRequestError{Status: http.StatusConflict, Code: service.StudioCodeInvalidRequest, Message: "character already exists"}
		}
		f.characters[item.ID] = item
		if f.characterOwners != nil {
			f.characterOwners[item.ID] = userID
		}
	}
	return item, nil
}

func (f studioBackendFake) UpdateCharacter(_ context.Context, userID int64, id string, item *service.StudioCharacter) (*service.StudioCharacter, error) {
	if f.characters == nil {
		return nil, &service.StudioRequestError{Status: http.StatusNotFound, Code: service.StudioCodeNotFound, Message: "character not found"}
	}
	if _, ok := f.characters[id]; !ok || (f.characterOwners != nil && f.characterOwners[id] != userID) {
		return nil, &service.StudioRequestError{Status: http.StatusNotFound, Code: service.StudioCodeNotFound, Message: "character not found"}
	}
	item.ID = id
	f.characters[id] = item
	return item, nil
}

func (f studioBackendFake) DeleteCharacter(_ context.Context, userID int64, id string) error {
	if f.characters == nil {
		return &service.StudioRequestError{Status: http.StatusNotFound, Code: service.StudioCodeNotFound, Message: "character not found"}
	}
	if _, ok := f.characters[id]; !ok || (f.characterOwners != nil && f.characterOwners[id] != userID) {
		return &service.StudioRequestError{Status: http.StatusNotFound, Code: service.StudioCodeNotFound, Message: "character not found"}
	}
	delete(f.characters, id)
	delete(f.characterOwners, id)
	return nil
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
		{name: "list characters", method: http.MethodGet, path: "/api/v1/studio/characters", call: func(h *StudioHandler, c *gin.Context) { h.ListCharacters(c) }},
		{name: "create character", method: http.MethodPost, path: "/api/v1/studio/characters", call: func(h *StudioHandler, c *gin.Context) { h.CreateCharacter(c) }},
		{name: "update character", method: http.MethodPut, path: "/api/v1/studio/characters/char_1", call: func(h *StudioHandler, c *gin.Context) { h.UpdateCharacter(c) }},
		{name: "delete character", method: http.MethodDelete, path: "/api/v1/studio/characters/char_1", call: func(h *StudioHandler, c *gin.Context) { h.DeleteCharacter(c) }},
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

func TestStudioCharactersCRUD(t *testing.T) {
	fake := studioBackendFake{
		characters:      map[string]*service.StudioCharacter{},
		characterOwners: map[string]int64{},
	}
	handler := newStudioHandler(fake)

	call := func(userID int64, method, path, body string, params gin.Params) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(method, path, bytes.NewBufferString(body))
		ctx.Request.Header.Set("Content-Type", "application/json")
		ctx.Params = params
		ctx.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: userID})
		switch method {
		case http.MethodGet:
			handler.ListCharacters(ctx)
		case http.MethodPost:
			handler.CreateCharacter(ctx)
		case http.MethodPut:
			handler.UpdateCharacter(ctx)
		case http.MethodDelete:
			handler.DeleteCharacter(ctx)
		}
		return recorder
	}

	// Create as user 4, then list shows it for user 4 and not for user 9.
	recorder := call(4, http.MethodPost, "/api/v1/studio/characters", `{"id":"char_1","name":"阿棠","ageRange":"28-32"}`, nil)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, int64(4), fake.characterOwners["char_1"])

	recorder = call(4, http.MethodGet, "/api/v1/studio/characters", "", nil)
	require.Equal(t, http.StatusOK, recorder.Code)
	var listed struct {
		Data []service.StudioCharacter `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &listed))
	require.Len(t, listed.Data, 1)
	require.Equal(t, "阿棠", listed.Data[0].Name)

	recorder = call(9, http.MethodGet, "/api/v1/studio/characters", "", nil)
	require.Equal(t, http.StatusOK, recorder.Code)
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &listed))
	require.Len(t, listed.Data, 0)

	// Duplicate create is a conflict.
	recorder = call(4, http.MethodPost, "/api/v1/studio/characters", `{"id":"char_1","name":"阿棠"}`, nil)
	require.Equal(t, http.StatusConflict, recorder.Code)

	// Empty name is a bad request.
	recorder = call(4, http.MethodPost, "/api/v1/studio/characters", `{"id":"char_2","name":"   "}`, nil)
	require.Equal(t, http.StatusBadRequest, recorder.Code)

	// Update renames the profile; another user gets a 404.
	recorder = call(4, http.MethodPut, "/api/v1/studio/characters/char_1", `{"id":"char_1","name":"阿棠二"}`, gin.Params{{Key: "id", Value: "char_1"}})
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	recorder = call(9, http.MethodPut, "/api/v1/studio/characters/char_1", `{"id":"char_1","name":"nope"}`, gin.Params{{Key: "id", Value: "char_1"}})
	require.Equal(t, http.StatusNotFound, recorder.Code)

	// Delete, then deleting again is a 404.
	recorder = call(4, http.MethodDelete, "/api/v1/studio/characters/char_1", "", gin.Params{{Key: "id", Value: "char_1"}})
	require.Equal(t, http.StatusOK, recorder.Code)
	recorder = call(4, http.MethodDelete, "/api/v1/studio/characters/char_1", "", gin.Params{{Key: "id", Value: "char_1"}})
	require.Equal(t, http.StatusNotFound, recorder.Code)

	// Updating a missing profile is a 404.
	recorder = call(4, http.MethodPut, "/api/v1/studio/characters/char_missing", `{"id":"char_missing","name":"x"}`, gin.Params{{Key: "id", Value: "char_missing"}})
	require.Equal(t, http.StatusNotFound, recorder.Code)
}
