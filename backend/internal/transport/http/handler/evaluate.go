package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/service"
)

type EvaluateHandler struct {
	svc      *service.EvaluationService
	validate *validator.Validate
}

func NewEvaluateHandler(svc *service.EvaluationService, v *validator.Validate) *EvaluateHandler {
	return &EvaluateHandler{svc: svc, validate: v}
}

func (h *EvaluateHandler) Handle(c *gin.Context) {
	var in domain.EvaluationContext
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.validate.Struct(in); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	result, err := h.svc.Evaluate(c.Request.Context(), in)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, result)
}
