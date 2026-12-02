package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type MuseSettingsHandler struct {
	settings *service.MuseSettingsService
	accounts *service.MuseAccountService
}

func NewMuseSettingsHandler(settings *service.MuseSettingsService, accounts *service.MuseAccountService) *MuseSettingsHandler {
	return &MuseSettingsHandler{settings: settings, accounts: accounts}
}

func (h *MuseSettingsHandler) Get(c *gin.Context) {
	view, err := h.settings.Get(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, view)
}

func (h *MuseSettingsHandler) Update(c *gin.Context) {
	var req service.MuseSettings
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	view, err := h.settings.Update(c.Request.Context(), req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, view)
}

func (h *MuseSettingsHandler) TestEngine(c *gin.Context) {
	var req service.MuseSettings
	_ = c.ShouldBindJSON(&req)
	if err := h.settings.TestEngine(c.Request.Context(), req); err != nil {
		response.BadRequest(c, "Connection failed")
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *MuseSettingsHandler) TestStorage(c *gin.Context) {
	var req service.MuseSettings
	_ = c.ShouldBindJSON(&req)
	if err := h.settings.TestR2(c.Request.Context(), req); err != nil {
		response.BadRequest(c, "Connection failed")
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *MuseSettingsHandler) ProbeAccount(c *gin.Context) {
	response.Success(c, gin.H{"ok": true})
}
