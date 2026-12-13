package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type studioBackend interface {
	PublicConfig(ctx context.Context) (service.StudioPublicConfig, error)
	GenerateImage(ctx context.Context, userID int64, body map[string]any) (*service.StudioCreation, error)
	GetImage(ctx context.Context, userID int64, id string) (*service.StudioCreation, error)
	// UploadReferenceImage stores a user-uploaded photo as a studio image
	// (canon close-up). No generation runs, so nothing is charged.
	UploadReferenceImage(ctx context.Context, userID int64, filename, contentType string, data []byte) (*service.StudioCreation, error)
	CreateVideo(ctx context.Context, userID int64, body map[string]any) (*service.StudioCreation, error)
	RefreshVideo(ctx context.Context, userID int64, id string) (*service.StudioCreation, error)
	List(ctx context.Context, userID int64, page, pageSize int) ([]*service.StudioCreation, int64, error)
	ListCharacters(ctx context.Context, userID int64) ([]*service.StudioCharacter, error)
	CreateCharacter(ctx context.Context, userID int64, item *service.StudioCharacter) (*service.StudioCharacter, error)
	UpdateCharacter(ctx context.Context, userID int64, id string, item *service.StudioCharacter) (*service.StudioCharacter, error)
	DeleteCharacter(ctx context.Context, userID int64, id string) error
	// Long-form chains (Layer 3, step-by-step confirmation mode).
	CreateChain(ctx context.Context, userID int64, characterID *string, texts []string) (*service.StudioChain, error)
	// CreateChainFromVideo starts a chain from one of the caller's
	// finished videos; AppendChainSegment adds one pending segment to a
	// chain waiting for confirmation (the merged continue flow).
	CreateChainFromVideo(ctx context.Context, userID int64, videoID string, texts []string) (*service.StudioChain, error)
	AppendChainSegment(ctx context.Context, userID int64, id string, text string) (*service.StudioChain, error)
	ListChains(ctx context.Context, userID int64) ([]*service.StudioChain, error)
	GetChain(ctx context.Context, userID int64, id string) (*service.StudioChain, error)
	ConfirmChain(ctx context.Context, userID int64, id string) (*service.StudioChain, error)
	RegenerateChainSegment(ctx context.Context, userID int64, id string, index int) (*service.StudioChain, error)
	StopChain(ctx context.Context, userID int64, id string) (*service.StudioChain, error)
}

// StudioHandler serves the Creation Center. Config is public. Generation uses
// the signed-in user and never requires an API key.
type StudioHandler struct {
	studio studioBackend
}

func NewStudioHandler(svc *service.StudioService) *StudioHandler {
	return newStudioHandler(svc)
}

func newStudioHandler(backend studioBackend) *StudioHandler {
	if backend == nil {
		return &StudioHandler{}
	}
	return &StudioHandler{studio: backend}
}

func (h *StudioHandler) Config(c *gin.Context) {
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	cfg, err := h.studio.PublicConfig(c.Request.Context())
	if err != nil {
		writeStudioError(c, err)
		return
	}
	response.Success(c, cfg)
}

func (h *StudioHandler) Images(c *gin.Context) {
	h.generate(c, false)
}

func (h *StudioHandler) Videos(c *gin.Context) {
	h.generate(c, true)
}

/* UploadReference stores a user-uploaded photo as a studio image (canon
 * close-up). Same multipart "image" field and 40 MiB cap as the generation
 * reference upload; the file is stored in R2, not sent to the engine, so
 * no generation runs and nothing is charged. */
func (h *StudioHandler) UploadReference(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	if err := c.Request.ParseMultipartForm(32 << 20); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	if c.Request.MultipartForm == nil || len(c.Request.MultipartForm.File["image"]) == 0 {
		response.BadRequest(c, "image is required")
		return
	}
	header := c.Request.MultipartForm.File["image"][0]
	file, err := header.Open()
	if err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, (40<<20)+1))
	if err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	item, err := h.studio.UploadReferenceImage(c.Request.Context(), userID, header.Filename, header.Header.Get("Content-Type"), raw)
	if err != nil {
		writeStudioError(c, err)
		return
	}
	response.Success(c, item.Public(time.Now()))
}

func (h *StudioHandler) generate(c *gin.Context, video bool) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	body, err := readMuseBody(c)
	if err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	var item *service.StudioCreation
	if video {
		item, err = h.studio.CreateVideo(c.Request.Context(), userID, body)
	} else {
		item, err = h.studio.GenerateImage(c.Request.Context(), userID, body)
	}
	if err != nil {
		writeStudioError(c, err)
		return
	}
	response.Success(c, item.Public(time.Now()))
}

func (h *StudioHandler) Video(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	item, err := h.studio.RefreshVideo(c.Request.Context(), userID, strings.TrimSpace(c.Param("id")))
	if err != nil {
		writeStudioError(c, err)
		return
	}
	response.Success(c, item.Public(time.Now()))
}

// Image returns one studio image by id for frontend polling while its
// background generation runs (the image counterpart of Video).
func (h *StudioHandler) Image(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	item, err := h.studio.GetImage(c.Request.Context(), userID, strings.TrimSpace(c.Param("id")))
	if err != nil {
		writeStudioError(c, err)
		return
	}
	response.Success(c, item.Public(time.Now()))
}

func (h *StudioHandler) Creations(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	page := studioQueryInt(c, "page", 1)
	pageSize := studioQueryInt(c, "page_size", 24)
	if pageSize > 60 {
		pageSize = 60
	}
	items, total, err := h.studio.List(c.Request.Context(), userID, page, pageSize)
	if err != nil {
		writeStudioError(c, err)
		return
	}
	now := time.Now()
	public := make([]service.StudioCreationPublic, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		public = append(public, item.Public(now))
	}
	response.Paginated(c, public, total, page, pageSize)
}

func studioUserID(c *gin.Context) (int64, bool) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		return 0, false
	}
	return subject.UserID, true
}

// ListCharacters returns the caller's own character profiles, most
// recently updated first.
func (h *StudioHandler) ListCharacters(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	items, err := h.studio.ListCharacters(c.Request.Context(), userID)
	if err != nil {
		writeStudioError(c, err)
		return
	}
	if items == nil {
		items = []*service.StudioCharacter{}
	}
	response.Success(c, items)
}

func (h *StudioHandler) CreateCharacter(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	var item service.StudioCharacter
	if err := c.ShouldBindJSON(&item); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	created, err := h.studio.CreateCharacter(c.Request.Context(), userID, &item)
	if err != nil {
		writeStudioError(c, err)
		return
	}
	response.Success(c, created)
}

func (h *StudioHandler) UpdateCharacter(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		response.BadRequest(c, "character id is required")
		return
	}
	var item service.StudioCharacter
	if err := c.ShouldBindJSON(&item); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	updated, err := h.studio.UpdateCharacter(c.Request.Context(), userID, id, &item)
	if err != nil {
		writeStudioError(c, err)
		return
	}
	response.Success(c, updated)
}

func (h *StudioHandler) DeleteCharacter(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		response.BadRequest(c, "character id is required")
		return
	}
	if err := h.studio.DeleteCharacter(c.Request.Context(), userID, id); err != nil {
		writeStudioError(c, err)
		return
	}
	response.Success(c, gin.H{"deleted": true, "id": id})
}

func studioQueryInt(c *gin.Context, key string, fallback int) int {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

// Long-form chains (Layer 3). Creating a chain starts segment 1 at once;
// every later segment starts only when the user confirms the previous one.

type studioChainCreateRequest struct {
	CharacterID *string `json:"character_id"`
	Segments    []struct {
		Text string `json:"text"`
	} `json:"segments"`
}

func (h *StudioHandler) CreateChain(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	var req studioChainCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	texts := make([]string, 0, len(req.Segments))
	for _, segment := range req.Segments {
		texts = append(texts, segment.Text)
	}
	chain, err := h.studio.CreateChain(c.Request.Context(), userID, req.CharacterID, texts)
	if err != nil {
		writeStudioError(c, err)
		return
	}
	response.Created(c, chain.Public())
}

// CreateChainFromVideo starts a chain from one of the caller's finished
// videos: segment 0 is that video, and the body carries 1–5 continuation
// segments. The chain lands in awaiting_confirmation; the frontend
// confirms to start the first continuation.
type studioChainFromVideoRequest struct {
	VideoID  string `json:"video_id"`
	Segments []struct {
		Text string `json:"text"`
	} `json:"segments"`
}

func (h *StudioHandler) CreateChainFromVideo(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	var req studioChainFromVideoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	texts := make([]string, 0, len(req.Segments))
	for _, segment := range req.Segments {
		texts = append(texts, segment.Text)
	}
	chain, err := h.studio.CreateChainFromVideo(c.Request.Context(), userID, req.VideoID, texts)
	if err != nil {
		writeStudioError(c, err)
		return
	}
	response.Created(c, chain.Public())
}

// AppendChainSegment adds one pending segment to a chain waiting for
// confirmation. It charges nothing; the confirm that starts the segment
// charges as usual.
type studioChainAppendSegmentRequest struct {
	Text string `json:"text"`
}

func (h *StudioHandler) AppendChainSegment(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	var req studioChainAppendSegmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	chain, err := h.studio.AppendChainSegment(c.Request.Context(), userID, strings.TrimSpace(c.Param("id")), req.Text)
	if err != nil {
		writeStudioError(c, err)
		return
	}
	response.Success(c, chain.Public())
}

func (h *StudioHandler) ListChains(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	chains, err := h.studio.ListChains(c.Request.Context(), userID)
	if err != nil {
		writeStudioError(c, err)
		return
	}
	public := make([]service.StudioChainPublic, 0, len(chains))
	for _, chain := range chains {
		if chain == nil {
			continue
		}
		public = append(public, chain.Public())
	}
	response.Success(c, public)
}

func (h *StudioHandler) GetChain(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	chain, err := h.studio.GetChain(c.Request.Context(), userID, strings.TrimSpace(c.Param("id")))
	if err != nil {
		writeStudioError(c, err)
		return
	}
	response.Success(c, chain.Public())
}

func (h *StudioHandler) ConfirmChain(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	chain, err := h.studio.ConfirmChain(c.Request.Context(), userID, strings.TrimSpace(c.Param("id")))
	if err != nil {
		writeStudioError(c, err)
		return
	}
	response.Success(c, chain.Public())
}

func (h *StudioHandler) RegenerateChainSegment(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	index, err := strconv.Atoi(strings.TrimSpace(c.Param("index")))
	if err != nil || index < 0 {
		response.BadRequest(c, "segment index is required")
		return
	}
	chain, err := h.studio.RegenerateChainSegment(c.Request.Context(), userID, strings.TrimSpace(c.Param("id")), index)
	if err != nil {
		writeStudioError(c, err)
		return
	}
	response.Success(c, chain.Public())
}

func (h *StudioHandler) StopChain(c *gin.Context) {
	userID, ok := studioUserID(c)
	if !ok {
		response.Unauthorized(c, "authentication required")
		return
	}
	if h == nil || h.studio == nil {
		response.Error(c, http.StatusServiceUnavailable, "Creation Center is unavailable")
		return
	}
	chain, err := h.studio.StopChain(c.Request.Context(), userID, strings.TrimSpace(c.Param("id")))
	if err != nil {
		writeStudioError(c, err)
		return
	}
	response.Success(c, chain.Public())
}

func writeStudioError(c *gin.Context, err error) {
	var req *service.StudioRequestError
	if errors.As(err, &req) && req != nil {
		status := req.Status
		if status == 0 {
			status = http.StatusBadRequest
		}
		response.ErrorWithDetails(c, status, req.Message, req.Code, nil)
		return
	}
	response.Error(c, http.StatusBadGateway, service.PublicStudioMessage(err))
}
