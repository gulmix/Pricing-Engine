package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/gulmix/pricing-engine/internal/service"
)

type EvaluationLogHandler struct {
	svc *service.EvaluationService
}

func NewEvaluationLogHandler(svc *service.EvaluationService) *EvaluationLogHandler {
	return &EvaluationLogHandler{svc: svc}
}

func (h *EvaluationLogHandler) List(c *gin.Context) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil || limit < 1 || limit > 100 {
		limit = 20
	}

	logs, err := h.svc.RecentLogs(c.Request.Context(), limit)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, logs)
}

func (h *EvaluationLogHandler) Stats(c *gin.Context) {
	stats, err := h.svc.Stats(c.Request.Context())
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, stats)
}
