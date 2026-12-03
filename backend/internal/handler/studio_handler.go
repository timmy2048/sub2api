package handler

import (
	"context"
	"errors"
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
	CreateVideo(ctx context.Context, userID int64, body map[string]any) (*service.StudioCreation, error)
	RefreshVideo(ctx context.Context, userID int64, id string) (*service.StudioCreation, error)
	List(ctx context.Context, userID int64, page, pageSize int) ([]*service.StudioCreation, int64, error)
	ListCharacters(ctx context.Context, userID int64) ([]*service.StudioCharacter, error)
	CreateCharacter(ctx context.Context, userID int64, item *service.StudioCharacter) (*service.StudioCharacter, error)
	UpdateCharacter(ctx context.Context, userID int64, id string, item *service.StudioCharacter) (*service.StudioCharacter, error)
	DeleteCharacter(ctx context.Context, userID int64, id string) error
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
