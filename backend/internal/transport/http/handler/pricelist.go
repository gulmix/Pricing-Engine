package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/service"
)

type PriceListHandler struct {
	svc      *service.PriceListService
	validate *validator.Validate
}

func NewPriceListHandler(svc *service.PriceListService, v *validator.Validate) *PriceListHandler {
	return &PriceListHandler{svc: svc, validate: v}
}

func (h *PriceListHandler) List(c *gin.Context) {
	var clientID *uuid.UUID
	if raw := c.Query("client_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			respondErr(c, http.StatusBadRequest, "invalid client_id")
			return
		}
		clientID = &id
	}

	pls, err := h.svc.List(c.Request.Context(), clientID)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, pls)
}

func (h *PriceListHandler) Create(c *gin.Context) {
	var in domain.CreatePriceListInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.validate.Struct(in); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	pl, err := h.svc.Create(c.Request.Context(), in)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusCreated, pl)
}

func (h *PriceListHandler) GetByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid id")
		return
	}

	pl, err := h.svc.GetByID(c.Request.Context(), id)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, pl)
}

func (h *PriceListHandler) Update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid id")
		return
	}

	var in domain.UpdatePriceListInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.validate.Struct(in); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	pl, err := h.svc.Update(c.Request.Context(), id, in)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, pl)
}

func (h *PriceListHandler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid id")
		return
	}

	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *PriceListHandler) ListItems(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid id")
		return
	}

	items, err := h.svc.ListItems(c.Request.Context(), id)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, items)
}

func (h *PriceListHandler) CreateItem(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid id")
		return
	}

	var in domain.CreatePriceListItemInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.validate.Struct(in); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	item, err := h.svc.CreateItem(c.Request.Context(), id, in)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusCreated, item)
}

func (h *PriceListHandler) DeleteItem(c *gin.Context) {
	itemID, err := uuid.Parse(c.Param("itemId"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid item id")
		return
	}

	if err := h.svc.DeleteItem(c.Request.Context(), itemID); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
