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
}
