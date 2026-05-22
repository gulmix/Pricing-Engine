package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/cache"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/repository"
)

type RuleService struct {
	repo  repository.RuleRepository
	cache cache.Cache
}

func NewRuleService(repo repository.RuleRepository, cache cache.Cache) *RuleService {
	return &RuleService{repo: repo, cache: cache}
}

func (s *RuleService) Create(ctx context.Context, in domain.CreateRuleInput) (*domain.Rule, error) {
	rule, err := s.repo.Create(ctx, in)
	if err != nil {
		return nil, err
	}
	_ = s.cache.DelByPrefix(ctx, evalCachePrefix(in.PriceListID))
	return rule, nil
}

func (s *RuleService) GetByID(ctx context.Context, id uuid.UUID) (*domain.Rule, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *RuleService) List(ctx context.Context, filter domain.RuleFilter) ([]*domain.Rule, error) {
	return s.repo.List(ctx, filter)
}

func (s *RuleService) Update(ctx context.Context, id uuid.UUID, in domain.UpdateRuleInput) (*domain.Rule, error) {
	rule, err := s.repo.Update(ctx, id, in)
	if err != nil {
		return nil, err
	}
	_ = s.cache.DelByPrefix(ctx, evalCachePrefix(rule.PriceListID))
	return rule, nil
}

func (s *RuleService) Delete(ctx context.Context, id uuid.UUID) (*domain.Rule, error) {
	rule, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return nil, err
	}
	_ = s.cache.DelByPrefix(ctx, evalCachePrefix(rule.PriceListID))
	return rule, nil
}
