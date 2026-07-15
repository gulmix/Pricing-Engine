package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type EvaluationContext struct {
	PriceListID uuid.UUID   `json:"price_list_id" validate:"required"`
	SKU         string      `json:"sku" validate:"required"`
	Client      ClientAttrs `json:"client"`
	Order       OrderAttrs  `json:"order"`
	At          time.Time   `json:"at"`
}

type ClientAttrs struct {
	ID           uuid.UUID `json:"id"`
	Segment      string    `json:"segment"`
	TenureMonths int       `json:"tenure_months"`
	AnnualVolume float64   `json:"annual_volume"`
}

type OrderAttrs struct {
	Total     decimal.Decimal `json:"total"`
	LineCount int             `json:"line_count"`
}

type AppliedRule struct {
	RuleID   uuid.UUID       `json:"rule_id"`
	Name     string          `json:"name"`
	Priority int             `json:"priority"`
	Delta    decimal.Decimal `json:"delta"`
}

type EvaluationResult struct {
	BasePrice    decimal.Decimal `json:"base_price"`
	FinalPrice   decimal.Decimal `json:"final_price"`
	Currency     string          `json:"currency"`
	AppliedRules []AppliedRule   `json:"applied_rules"`
	CacheHit     bool            `json:"cache_hit"`
	Forecast     *DemandForecast `json:"forecast,omitempty"`
}

type ForecastPoint struct {
	Day string  `json:"day"`
	P10 float64 `json:"p10"`
	P50 float64 `json:"p50"`
	P90 float64 `json:"p90"`
}

type DemandForecast struct {
	PredictedDemand    float64         `json:"predicted_demand"`
	DailyMean          float64         `json:"daily_mean"`
	ConfidenceInterval [2]float64      `json:"confidence_interval"`
	HorizonDays        int             `json:"horizon_days"`
	Model              string          `json:"model"`
	ModelVersion       string          `json:"model_version,omitempty"`
	Daily              []ForecastPoint `json:"daily,omitempty"`
}

type ForecastInput struct {
	SKU         string
	Client      ClientAttrs
	HorizonDays int
	History     []SalesPoint
}

type SalesPoint struct {
	Day string  `json:"day"` // YYYY-MM-DD
	Qty float64 `json:"qty"`
}
