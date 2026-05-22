package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/cache"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/repository"
)

type PriceListService struct {
	repo  repository.PriceListRepository
	cache cache.Cache
}

func NewPriceListService(repo repository.PriceListRepository, cache cache.Cache) *PriceListService {
	return &PriceListService{repo: repo, cache: cache}
}

func (s *PriceListService) Create(ctx context.Context, in domain.CreatePriceListInput) (*domain.PriceList, error) {
	return s.repo.Create(ctx, in)
}

func (s *PriceListService) GetByID(ctx context.Context, id uuid.UUID) (*domain.PriceList, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *PriceListService) List(ctx context.Context, clientID *uuid.UUID) ([]*domain.PriceList, error) {
	return s.repo.List(ctx, clientID)
}

func (s *PriceListService) Update(ctx context.Context, id uuid.UUID, in domain.UpdatePriceListInput) (*domain.PriceList, error) {
	pl, err := s.repo.Update(ctx, id, in)
	if err != nil {
		return nil, err
	}
	_ = s.cache.DelByPrefix(ctx, evalCachePrefix(id))
	return pl, nil
}

func (s *PriceListService) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	_ = s.cache.DelByPrefix(ctx, evalCachePrefix(id))
	return nil
}

func (s *PriceListService) ListItems(ctx context.Context, priceListID uuid.UUID) ([]*domain.PriceListItem, error) {
	return s.repo.ListItems(ctx, priceListID)
}

func (s *PriceListService) CreateItem(ctx context.Context, priceListID uuid.UUID, in domain.CreatePriceListItemInput) (*domain.PriceListItem, error) {
	item, err := s.repo.CreateItem(ctx, priceListID, in)
	if err != nil {
		return nil, err
	}
	_ = s.cache.Del(ctx, evalCacheKey(priceListID, item.SKU))
	return item, nil
}

func (s *PriceListService) DeleteItem(ctx context.Context, itemID uuid.UUID) error {
	return s.repo.DeleteItem(ctx, itemID)
}

func evalCachePrefix(priceListID uuid.UUID) string {
	return fmt.Sprintf("eval:%s:", priceListID)
}

func evalCacheKey(priceListID uuid.UUID, sku string) string {
	return fmt.Sprintf("eval:%s:%s", priceListID, sku)
}
