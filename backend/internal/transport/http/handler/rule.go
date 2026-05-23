package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/service"
)

type RuleHandler struct {
	svc      *service.RuleService
	validate *validator.Validate
}

func NewRuleHandler(svc *service.RuleService, v *validator.Validate) *RuleHandler {
	return &RuleHandler{svc: svc, validate: v}
}

func (h *RuleHandler) List(c *gin.Context) {
	priceListID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid price_list_id")
		return
	}

	rules, err := h.svc.List(c.Request.Context(), domain.RuleFilter{PriceListID: &priceListID})
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, rules)
}

func (h *RuleHandler) Create(c *gin.Context) {
	priceListID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid price_list_id")
		return
	}

	var in domain.CreateRuleInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	in.PriceListID = priceListID

	if err := h.validate.Struct(in); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	rule, err := h.svc.Create(c.Request.Context(), in)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusCreated, rule)
}

func (h *RuleHandler) GetByID(c *gin.Context) {
	ruleID, err := uuid.Parse(c.Param("ruleId"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid rule id")
		return
	}

	rule, err := h.svc.GetByID(c.Request.Context(), ruleID)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, rule)
}

func (h *RuleHandler) Update(c *gin.Context) {
	ruleID, err := uuid.Parse(c.Param("ruleId"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid rule id")
		return
	}

	var in domain.UpdateRuleInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}

	rule, err := h.svc.Update(c.Request.Context(), ruleID, in)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, rule)
}

func (h *RuleHandler) Delete(c *gin.Context) {
	ruleID, err := uuid.Parse(c.Param("ruleId"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid rule id")
		return
	}

	if _, err := h.svc.Delete(c.Request.Context(), ruleID); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
