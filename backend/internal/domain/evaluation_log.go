package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type EvaluationLog struct {
	ID           uuid.UUID       `json:"id"`
	UserID       *uuid.UUID      `json:"user_id,omitempty"`
	PriceListID  uuid.UUID       `json:"price_list_id"`
	SKU          string          `json:"sku"`
	BasePrice    decimal.Decimal `json:"base_price"`
	FinalPrice   decimal.Decimal `json:"final_price"`
	Currency     string          `json:"currency"`
	AppliedRules []AppliedRule   `json:"applied_rules"`
	CacheHit     bool            `json:"cache_hit"`
	CreatedAt    time.Time       `json:"created_at"`
}

type EvaluationStats struct {
	Total24h     int     `json:"total_24h"`
	CacheHitRate float64 `json:"cache_hit_rate"`
}
