package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/domain"
)

type PriceListRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.PriceList, error)
	List(ctx context.Context, clientID *uuid.UUID) ([]*domain.PriceList, error)
	Create(ctx context.Context, in domain.CreatePriceListInput) (*domain.PriceList, error)
	Update(ctx context.Context, id uuid.UUID, in domain.UpdatePriceListInput) (*domain.PriceList, error)
	Delete(ctx context.Context, id uuid.UUID) error

	GetItemBySKU(ctx context.Context, priceListID uuid.UUID, sku string) (*domain.PriceListItem, error)
	ListItems(ctx context.Context, priceListID uuid.UUID) ([]*domain.PriceListItem, error)
	CreateItem(ctx context.Context, priceListID uuid.UUID, in domain.CreatePriceListItemInput) (*domain.PriceListItem, error)
	DeleteItem(ctx context.Context, itemID uuid.UUID) error
}
