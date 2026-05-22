package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type PriceList struct {
	ID        uuid.UUID  `json:"id"`
	ClientID  uuid.UUID  `json:"client_id"`
	Name      string     `json:"name"`
	Currency  string     `json:"currency"`
	ValidFrom *time.Time `json:"valid_from,omitempty"`
	ValidTo   *time.Time `json:"valid_to,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

type PriceListItem struct {
	ID          uuid.UUID        `json:"id"`
	PriceListID uuid.UUID        `json:"price_list_id"`
	SKU         string           `json:"sku"`
	BasePrice   decimal.Decimal  `json:"base_price"`
	MinPrice    *decimal.Decimal `json:"min_price,omitempty"`
	MaxPrice    *decimal.Decimal `json:"max_price,omitempty"`
}

type CreatePriceListInput struct {
	ClientID  uuid.UUID  `json:"client_id"  validate:"required"`
	Name      string     `json:"name"       validate:"required,min=1,max=255"`
	Currency  string     `json:"currency"   validate:"required,len=3"`
	ValidFrom *time.Time `json:"valid_from"`
	ValidTo   *time.Time `json:"valid_to"`
}

type CreatePriceListItemInput struct {
	SKU       string           `json:"sku" validate:"required,min=1,max=100"`
	BasePrice decimal.Decimal  `json:"base_price" validate:"required"`
	MinPrice  *decimal.Decimal `json:"min_price"`
	MaxPrice  *decimal.Decimal `json:"max_price"`
}

type UpdatePriceListInput struct {
	Name      *string    `json:"name"      validate:"omitempty,min=1,max=255"`
	Currency  *string    `json:"currency"  validate:"omitempty,len=3"`
	ValidFrom *time.Time `json:"valid_from"`
	ValidTo   *time.Time `json:"valid_to"`
}
