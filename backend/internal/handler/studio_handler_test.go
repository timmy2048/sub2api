package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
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
	chains          map[string]*service.StudioChain
	chainOwners     map[string]int64
	chainErr        error
}

func (f studioBackendFake) PublicConfig(context.Context) (service.StudioPublicConfig, error) {
	return f.cfg, nil
}

func (f studioBackendFake) GenerateImage(context.Context, int64, map[string]any) (*service.StudioCreation, error) {
	return nil, &service.StudioRequestError{Status: http.StatusPaymentRequired, Code: service.StudioCodeInsufficientBalance, Message: "Insufficient balance"}
}

func (f studioBackendFake) UploadReferenceImage(_ context.Context, userID int64, filename, contentType string, data []byte) (*service.StudioCreation, error) {
	if len(data) == 0 {
		return nil, &service.StudioRequestError{Status: http.StatusBadRequest, Code: service.StudioCodeInvalidRequest, Message: "image is required"}
	}
	future := time.Now().Add(12 * time.Hour)
	return &service.StudioCreation{
		ID: "img_upload", UserID: userID, Kind: "image", Mode: service.StudioModeUpload, Model: "muse-image",
		Status: "completed", MediaURL: "https://cdn.example/upload.png", Cost: 0,
		CreatedAt: time.Now(), ExpiresAt: &future,
	}, nil
}

func (f studioBackendFake) GetImage(_ context.Context, userID int64, id string) (*service.StudioCreation, error) {
	for _, item := range f.items {
		if item.ID == id && item.UserID == userID {
			return item, nil
		}
	}
	return nil, &service.StudioRequestError{Status: http.StatusNotFound, Code: service.StudioCodeNotFound, Message: "image not found"}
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

// Long-form chains (Layer 3): the fake stores one chain per id, scoped by
// owner, and mirrors the service's validation errors for empty input.

func (f studioBackendFake) CreateChain(_ context.Context, userID int64, characterID *string, texts []string) (*service.StudioChain, error) {
	if f.chainErr != nil {
		return nil, f.chainErr
	}
	if len(texts) < 1 || len(texts) > service.StudioChainMaxSegments {
		return nil, &service.StudioRequestError{Status: http.StatusBadRequest, Code: service.StudioCodeInvalidRequest, Message: "a chain needs 1 to 6 segments"}
	}
	for _, text := range texts {
		if strings.TrimSpace(text) == "" {
			return nil, &service.StudioRequestError{Status: http.StatusBadRequest, Code: service.StudioCodeInvalidRequest, Message: "segment text is required"}
		}
	}
	chain := &service.StudioChain{
		ID: "chn_test", UserID: userID, CharacterID: characterID,
		Status: service.StudioChainStatusActive, CurrentIndex: 0, TargetSteps: len(texts),
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	for i, text := range texts {
		status := service.StudioChainSegmentPending
		if i == 0 {
			status = service.StudioChainSegmentGenerating
		}
		chain.Segments = append(chain.Segments, &service.StudioChainSegment{Index: i, Text: text, Status: status})
	}
	if f.chains != nil {
		f.chains[chain.ID] = chain
		if f.chainOwners != nil {
			f.chainOwners[chain.ID] = userID
		}
	}
	return chain, nil
}

func (f studioBackendFake) CreateChainFromVideo(_ context.Context, userID int64, videoID string, texts []string) (*service.StudioChain, error) {
	if f.chainErr != nil {
		return nil, f.chainErr
	}
	if strings.TrimSpace(videoID) == "" {
		return nil, &service.StudioRequestError{Status: http.StatusBadRequest, Code: service.StudioCodeInvalidRequest, Message: "video_id is required"}
	}
	if len(texts) < 1 || len(texts) > service.StudioChainMaxSegments-1 {
		return nil, &service.StudioRequestError{Status: http.StatusBadRequest, Code: service.StudioCodeInvalidRequest, Message: "a chain needs 1 to 5 continuation segments"}
	}
	for _, text := range texts {
		if strings.TrimSpace(text) == "" {
			return nil, &service.StudioRequestError{Status: http.StatusBadRequest, Code: service.StudioCodeInvalidRequest, Message: "segment text is required"}
		}
	}
	chain := &service.StudioChain{
		ID: "chn_from_video", UserID: userID,
		Status: service.StudioChainStatusAwaitingConfirmation, CurrentIndex: 0, TargetSteps: 1 + len(texts),
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	chain.Segments = append(chain.Segments, &service.StudioChainSegment{Index: 0, Text: "source video", Status: service.StudioChainSegmentDone, VideoID: videoID, SourceVideo: true})
	for i, text := range texts {
		chain.Segments = append(chain.Segments, &service.StudioChainSegment{Index: i + 1, Text: text, Status: service.StudioChainSegmentPending})
	}
	if f.chains != nil {
		f.chains[chain.ID] = chain
		if f.chainOwners != nil {
			f.chainOwners[chain.ID] = userID
		}
	}
	return chain, nil
}

func (f studioBackendFake) AppendChainSegment(_ context.Context, userID int64, id string, text string) (*service.StudioChain, error) {
	chain, err := f.chainOwned(userID, id)
	if err != nil {
		return nil, err
	}
	if chain.Status != service.StudioChainStatusAwaitingConfirmation {
		return nil, &service.StudioRequestError{Status: http.StatusConflict, Code: service.StudioCodeInvalidRequest, Message: "segments can only be appended while the chain is waiting for confirmation"}
	}
	if len(chain.Segments) >= service.StudioChainMaxSegments {
		return nil, &service.StudioRequestError{Status: http.StatusConflict, Code: service.StudioCodeInvalidRequest, Message: "a chain has at most 6 segments"}
	}
	if strings.TrimSpace(text) == "" {
		return nil, &service.StudioRequestError{Status: http.StatusBadRequest, Code: service.StudioCodeInvalidRequest, Message: "segment text is required"}
	}
	chain.Segments = append(chain.Segments, &service.StudioChainSegment{Index: len(chain.Segments), Text: text, Status: service.StudioChainSegmentPending})
	chain.TargetSteps = len(chain.Segments)
	return chain, nil
}

func (f studioBackendFake) ListChains(_ context.Context, userID int64) ([]*service.StudioChain, error) {
	if f.chainErr != nil {
		return nil, f.chainErr
	}
	items := []*service.StudioChain{}
	for id, chain := range f.chains {
		if f.chainOwners == nil || f.chainOwners[id] == userID {
			items = append(items, chain)
		}
	}
	return items, nil
}

func (f studioBackendFake) chainOwned(userID int64, id string) (*service.StudioChain, error) {
	if f.chainErr != nil {
		return nil, f.chainErr
	}
	chain, ok := f.chains[id]
	if !ok || chain == nil || (f.chainOwners != nil && f.chainOwners[id] != userID) {
		return nil, &service.StudioRequestError{Status: http.StatusNotFound, Code: service.StudioCodeNotFound, Message: "chain not found"}
	}
	return chain, nil
}

func (f studioBackendFake) GetChain(_ context.Context, userID int64, id string) (*service.StudioChain, error) {
	return f.chainOwned(userID, id)
}

func (f studioBackendFake) ConfirmChain(_ context.Context, userID int64, id string) (*service.StudioChain, error) {
	return f.chainOwned(userID, id)
}

func (f studioBackendFake) RegenerateChainSegment(_ context.Context, userID int64, id string, index int) (*service.StudioChain, error) {
	chain, err := f.chainOwned(userID, id)
	if err != nil {
		return nil, err
	}
	if index < 0 || index >= len(chain.Segments) {
		return nil, &service.StudioRequestError{Status: http.StatusNotFound, Code: service.StudioCodeNotFound, Message: "segment not found"}
	}
	return chain, nil
}

func (f studioBackendFake) StopChain(_ context.Context, userID int64, id string) (*service.StudioChain, error) {
	chain, err := f.chainOwned(userID, id)
	if err != nil {
		return nil, err
	}
	chain.Status = service.StudioChainStatusStopped
	return chain, nil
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
		{name: "upload reference", method: http.MethodPost, path: "/api/v1/studio/uploads", call: func(h *StudioHandler, c *gin.Context) { h.UploadReference(c) }},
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

func TestStudioUploadReference(t *testing.T) {
	handler := newStudioHandler(studioBackendFake{})
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("image", "canon.png")
	require.NoError(t, err)
	_, err = part.Write([]byte{0x89, 0x50, 0x4e, 0x47})
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/v1/studio/uploads", &buf)
	ctx.Request.Header.Set("Content-Type", writer.FormDataContentType())
	ctx.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 7})
	handler.UploadReference(ctx)

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var body struct {
		Data service.StudioCreationPublic `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Equal(t, "img_upload", body.Data.ID)
	require.Equal(t, "upload", body.Data.Mode)
	require.Equal(t, "https://cdn.example/upload.png", body.Data.MediaURL)
	require.InDelta(t, 0, body.Data.Cost, 1e-9)
	require.False(t, body.Data.Expired)
}

func TestStudioUploadReferenceRequiresFile(t *testing.T) {
	handler := newStudioHandler(studioBackendFake{})
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	require.NoError(t, writer.Close())

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/v1/studio/uploads", &buf)
	ctx.Request.Header.Set("Content-Type", writer.FormDataContentType())
	ctx.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 7})
	handler.UploadReference(ctx)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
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

func TestStudioChainRoutesRejectAnonymous(t *testing.T) {
	handler := newStudioHandler(studioBackendFake{})
	cases := []struct {
		name   string
		method string
		path   string
		params gin.Params
		call   func(*StudioHandler, *gin.Context)
	}{
		{name: "create", method: http.MethodPost, path: "/api/v1/studio/chains", call: func(h *StudioHandler, c *gin.Context) { h.CreateChain(c) }},
		{name: "from-video", method: http.MethodPost, path: "/api/v1/studio/chains/from-video", call: func(h *StudioHandler, c *gin.Context) { h.CreateChainFromVideo(c) }},
		{name: "append", method: http.MethodPost, path: "/api/v1/studio/chains/chn_1/segments", params: gin.Params{{Key: "id", Value: "chn_1"}}, call: func(h *StudioHandler, c *gin.Context) { h.AppendChainSegment(c) }},
		{name: "list", method: http.MethodGet, path: "/api/v1/studio/chains", call: func(h *StudioHandler, c *gin.Context) { h.ListChains(c) }},
		{name: "get", method: http.MethodGet, path: "/api/v1/studio/chains/chn_1", params: gin.Params{{Key: "id", Value: "chn_1"}}, call: func(h *StudioHandler, c *gin.Context) { h.GetChain(c) }},
		{name: "confirm", method: http.MethodPost, path: "/api/v1/studio/chains/chn_1/confirm", params: gin.Params{{Key: "id", Value: "chn_1"}}, call: func(h *StudioHandler, c *gin.Context) { h.ConfirmChain(c) }},
		{name: "regenerate", method: http.MethodPost, path: "/api/v1/studio/chains/chn_1/segments/0/regenerate", params: gin.Params{{Key: "id", Value: "chn_1"}, {Key: "index", Value: "0"}}, call: func(h *StudioHandler, c *gin.Context) { h.RegenerateChainSegment(c) }},
		{name: "stop", method: http.MethodPost, path: "/api/v1/studio/chains/chn_1/stop", params: gin.Params{{Key: "id", Value: "chn_1"}}, call: func(h *StudioHandler, c *gin.Context) { h.StopChain(c) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(`{"segments":[{"text":"x"}]}`))
			ctx.Request.Header.Set("Content-Type", "application/json")
			ctx.Params = tc.params
			tc.call(handler, ctx)
			require.Equal(t, http.StatusUnauthorized, recorder.Code)
		})
	}
}

func TestStudioChainsCRUD(t *testing.T) {
	fake := studioBackendFake{
		chains:      map[string]*service.StudioChain{},
		chainOwners: map[string]int64{},
	}
	handler := newStudioHandler(fake)

	call := func(userID int64, method, path, body string, params gin.Params, which string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(method, path, bytes.NewBufferString(body))
		ctx.Request.Header.Set("Content-Type", "application/json")
		ctx.Params = params
		ctx.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: userID})
		switch which {
		case "create":
			handler.CreateChain(ctx)
		case "from-video":
			handler.CreateChainFromVideo(ctx)
		case "append":
			handler.AppendChainSegment(ctx)
		case "list":
			handler.ListChains(ctx)
		case "get":
			handler.GetChain(ctx)
		case "confirm":
			handler.ConfirmChain(ctx)
		case "regenerate":
			handler.RegenerateChainSegment(ctx)
		case "stop":
			handler.StopChain(ctx)
		}
		return recorder
	}
	decodeChain := func(t *testing.T, recorder *httptest.ResponseRecorder) service.StudioChainPublic {
		t.Helper()
		var body struct {
			Data service.StudioChainPublic `json:"data"`
		}
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
		return body.Data
	}

	// Create as user 7: 201, segment 1 generating, segment 2 pending.
	recorder := call(7, http.MethodPost, "/api/v1/studio/chains", `{"segments":[{"text":"first"},{"text":"second"}]}`, nil, "create")
	require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
	created := decodeChain(t, recorder)
	require.Equal(t, "chn_test", created.ID)
	require.Equal(t, service.StudioChainStatusActive, created.Status)
	require.Equal(t, 2, created.TargetSteps)
	require.Len(t, created.Segments, 2)
	require.Equal(t, service.StudioChainSegmentGenerating, created.Segments[0].Status)
	require.Equal(t, service.StudioChainSegmentPending, created.Segments[1].Status)
	require.Nil(t, created.Segments[0].VideoID)

	// List shows it for user 7 and not for user 9.
	recorder = call(7, http.MethodGet, "/api/v1/studio/chains", "", nil, "list")
	require.Equal(t, http.StatusOK, recorder.Code)
	var listed struct {
		Data []service.StudioChainPublic `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &listed))
	require.Len(t, listed.Data, 1)
	recorder = call(9, http.MethodGet, "/api/v1/studio/chains", "", nil, "list")
	require.Equal(t, http.StatusOK, recorder.Code)
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &listed))
	require.Len(t, listed.Data, 0)

	// Get works for the owner and 404s for anyone else.
	recorder = call(7, http.MethodGet, "/api/v1/studio/chains/chn_test", "", gin.Params{{Key: "id", Value: "chn_test"}}, "get")
	require.Equal(t, http.StatusOK, recorder.Code)
	recorder = call(9, http.MethodGet, "/api/v1/studio/chains/chn_test", "", gin.Params{{Key: "id", Value: "chn_test"}}, "get")
	require.Equal(t, http.StatusNotFound, recorder.Code)
	recorder = call(7, http.MethodGet, "/api/v1/studio/chains/chn_missing", "", gin.Params{{Key: "id", Value: "chn_missing"}}, "get")
	require.Equal(t, http.StatusNotFound, recorder.Code)

	// Confirm and regenerate pass through; unknown segments 404.
	recorder = call(7, http.MethodPost, "/api/v1/studio/chains/chn_test/confirm", "", gin.Params{{Key: "id", Value: "chn_test"}}, "confirm")
	require.Equal(t, http.StatusOK, recorder.Code)
	recorder = call(7, http.MethodPost, "/api/v1/studio/chains/chn_test/segments/0/regenerate", "", gin.Params{{Key: "id", Value: "chn_test"}, {Key: "index", Value: "0"}}, "regenerate")
	require.Equal(t, http.StatusOK, recorder.Code)
	recorder = call(7, http.MethodPost, "/api/v1/studio/chains/chn_test/segments/5/regenerate", "", gin.Params{{Key: "id", Value: "chn_test"}, {Key: "index", Value: "5"}}, "regenerate")
	require.Equal(t, http.StatusNotFound, recorder.Code)

	// A non-numeric or negative segment index is a bad request.
	recorder = call(7, http.MethodPost, "/api/v1/studio/chains/chn_test/segments/abc/regenerate", "", gin.Params{{Key: "id", Value: "chn_test"}, {Key: "index", Value: "abc"}}, "regenerate")
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	recorder = call(7, http.MethodPost, "/api/v1/studio/chains/chn_test/segments/-1/regenerate", "", gin.Params{{Key: "id", Value: "chn_test"}, {Key: "index", Value: "-1"}}, "regenerate")
	require.Equal(t, http.StatusBadRequest, recorder.Code)

	// Stop marks the chain stopped.
	recorder = call(7, http.MethodPost, "/api/v1/studio/chains/chn_test/stop", "", gin.Params{{Key: "id", Value: "chn_test"}}, "stop")
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, service.StudioChainStatusStopped, decodeChain(t, recorder).Status)

	// From-video: 201, segment 0 is the source video (done, $0), the
	// continuation is pending, and the chain waits for confirmation.
	recorder = call(7, http.MethodPost, "/api/v1/studio/chains/from-video", `{"video_id":"vid_9","segments":[{"text":"the cat jumps down"}]}`, nil, "from-video")
	require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
	continued := decodeChain(t, recorder)
	require.Equal(t, "chn_from_video", continued.ID)
	require.Equal(t, service.StudioChainStatusAwaitingConfirmation, continued.Status)
	require.Equal(t, 2, continued.TargetSteps)
	require.Len(t, continued.Segments, 2)
	require.True(t, continued.Segments[0].SourceVideo)
	require.Equal(t, service.StudioChainSegmentDone, continued.Segments[0].Status)
	require.NotNil(t, continued.Segments[0].VideoID)
	require.Equal(t, "vid_9", *continued.Segments[0].VideoID)
	require.Equal(t, service.StudioChainSegmentPending, continued.Segments[1].Status)

	// Append grows the waiting chain; another user gets a 404, empty
	// text is a bad request.
	recorder = call(7, http.MethodPost, "/api/v1/studio/chains/chn_from_video/segments", `{"text":"the cat walks to its bowl"}`, gin.Params{{Key: "id", Value: "chn_from_video"}}, "append")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Len(t, decodeChain(t, recorder).Segments, 3)
	require.Equal(t, 3, decodeChain(t, recorder).TargetSteps)
	recorder = call(9, http.MethodPost, "/api/v1/studio/chains/chn_from_video/segments", `{"text":"nope"}`, gin.Params{{Key: "id", Value: "chn_from_video"}}, "append")
	require.Equal(t, http.StatusNotFound, recorder.Code)
	recorder = call(7, http.MethodPost, "/api/v1/studio/chains/chn_from_video/segments", `{"text":"   "}`, gin.Params{{Key: "id", Value: "chn_from_video"}}, "append")
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	recorder = call(7, http.MethodPost, "/api/v1/studio/chains/chn_from_video/segments", `{bad json`, gin.Params{{Key: "id", Value: "chn_from_video"}}, "append")
	require.Equal(t, http.StatusBadRequest, recorder.Code)

	// From-video with no continuations is a bad request.
	recorder = call(7, http.MethodPost, "/api/v1/studio/chains/from-video", `{"video_id":"vid_9","segments":[]}`, nil, "from-video")
	require.Equal(t, http.StatusBadRequest, recorder.Code)

	// Empty segments and invalid JSON are bad requests.
	recorder = call(7, http.MethodPost, "/api/v1/studio/chains", `{"segments":[]}`, nil, "create")
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	recorder = call(7, http.MethodPost, "/api/v1/studio/chains", `{bad json`, nil, "create")
	require.Equal(t, http.StatusBadRequest, recorder.Code)

	// A service-level conflict (e.g. confirming a segment that is not
	// awaiting confirmation) maps through with its status and message.
	conflictHandler := newStudioHandler(studioBackendFake{chainErr: &service.StudioRequestError{
		Status: http.StatusConflict, Code: service.StudioCodeInvalidRequest, Message: "the current segment is not awaiting confirmation",
	}})
	recorder = httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/v1/studio/chains/chn_test/confirm", nil)
	ctx.Params = gin.Params{{Key: "id", Value: "chn_test"}}
	ctx.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 7})
	conflictHandler.ConfirmChain(ctx)
	require.Equal(t, http.StatusConflict, recorder.Code)
	require.Contains(t, recorder.Body.String(), "not awaiting confirmation")
}
