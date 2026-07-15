package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/service"
)

type AnalyticsHandler struct {
	svc *service.AnalyticsService
}

func NewAnalyticsHandler(svc *service.AnalyticsService) *AnalyticsHandler {
	return &AnalyticsHandler{svc: svc}
}

func (h *AnalyticsHandler) Forecast(c *gin.Context) {
	sku := c.Param("sku")
	if sku == "" {
		respondErr(c, http.StatusBadRequest, "sku is required")
		return
	}

	horizon, err := strconv.Atoi(c.DefaultQuery("horizon", "30"))
	if err != nil || horizon < 1 || horizon > 365 {
		respondErr(c, http.StatusUnprocessableEntity, "horizon must be between 1 and 365")
		return
	}

	tenure, _ := strconv.Atoi(c.DefaultQuery("tenure_months", "0"))
	volume, _ := strconv.ParseFloat(c.DefaultQuery("annual_volume", "0"), 64)

	in := domain.ForecastInput{
		SKU:         sku,
		HorizonDays: horizon,
		Client: domain.ClientAttrs{
			Segment:      c.DefaultQuery("segment", "default"),
			TenureMonths: tenure,
			AnnualVolume: volume,
		},
	}

	fc, err := h.svc.Forecast(c.Request.Context(), in)
	if err != nil {
		if errors.Is(err, service.ErrForecastUnavailable) {
			respondErr(c, http.StatusServiceUnavailable, "forecast service unavailable")
			return
		}
		handleErr(c, err)
		return
	}

	respond(c, http.StatusOK, fc)
}
