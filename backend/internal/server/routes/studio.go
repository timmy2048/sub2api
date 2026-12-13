package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterStudioRoutes registers the Creation Center.
// Config is public. Image, video, and history routes require a user session
// and do not accept an API key.
func RegisterStudioRoutes(
	v1 *gin.RouterGroup,
	h *handler.Handlers,
	jwtAuth middleware.JWTAuthMiddleware,
	settingService *service.SettingService,
	panelRateLimiter *middleware.PanelRateLimiter,
) {
	if h == nil || h.Studio == nil {
		return
	}
	public := v1.Group("/studio")
	public.Use(panelRateLimiter.PublicIP())
	{
		public.GET("/config", h.Studio.Config)
	}

	authenticated := v1.Group("/studio")
	authenticated.Use(gin.HandlerFunc(jwtAuth))
	authenticated.Use(middleware.BackendModeUserGuard(settingService))
	authenticated.Use(panelRateLimiter.Global())
	{
		authenticated.POST("/images", h.Studio.Images)
		authenticated.GET("/images/:id", h.Studio.Image)
		authenticated.POST("/uploads", h.Studio.UploadReference)
		authenticated.POST("/videos", h.Studio.Videos)
		authenticated.GET("/videos/:id", h.Studio.Video)
		authenticated.GET("/creations", h.Studio.Creations)
		authenticated.GET("/characters", h.Studio.ListCharacters)
		authenticated.POST("/characters", h.Studio.CreateCharacter)
		authenticated.PUT("/characters/:id", h.Studio.UpdateCharacter)
		authenticated.DELETE("/characters/:id", h.Studio.DeleteCharacter)
		authenticated.POST("/chains", h.Studio.CreateChain)
		authenticated.POST("/chains/from-video", h.Studio.CreateChainFromVideo)
		authenticated.GET("/chains", h.Studio.ListChains)
		authenticated.GET("/chains/:id", h.Studio.GetChain)
		authenticated.POST("/chains/:id/confirm", h.Studio.ConfirmChain)
		authenticated.POST("/chains/:id/segments", h.Studio.AppendChainSegment)
		authenticated.POST("/chains/:id/segments/:index/regenerate", h.Studio.RegenerateChainSegment)
		authenticated.POST("/chains/:id/stop", h.Studio.StopChain)
	}
}
