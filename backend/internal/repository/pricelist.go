package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/domain"
)

type PriceListRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.PriceList, error)
	etItemBySKU(ctx context.Context, priceListID uuid.UUID, sku string) (*domain.PriceListItem, error)
	Create(ctx context.Context, in domain.CreatePriceListInput) (*domain.PriceList, error)
}
