package admin

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// ExclusiveUsageHandler 提供专属用量看板接口。
type ExclusiveUsageHandler struct {
	svc *service.ExclusiveUsageService
}

func NewExclusiveUsageHandler(svc *service.ExclusiveUsageService) *ExclusiveUsageHandler {
	return &ExclusiveUsageHandler{svc: svc}
}

// GetReport handles GET /api/v1/admin/exclusive-usage?group_id=&hours=
func (h *ExclusiveUsageHandler) GetReport(c *gin.Context) {
	groupID, _ := strconv.ParseInt(c.Query("group_id"), 10, 64)
	hours, _ := strconv.Atoi(c.Query("hours"))
	report, err := h.svc.GetReport(c.Request.Context(), groupID, hours)
	if err != nil {
		response.InternalError(c, "failed to load exclusive usage report")
		return
	}
	response.Success(c, report)
}
