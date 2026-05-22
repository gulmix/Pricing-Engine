package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gulmix/pricing-engine/internal/cache"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/engine"
	"github.com/gulmix/pricing-engine/internal/repository"
)

type EvaluationService struct {
	priceLists repository.PriceListRepository
	evaluator  *engine.Evaluator
	cache      cache.Cache
	cacheTTL   time.Duration
}

func NewEvaluationService(
	priceLists repository.PriceListRepository,
	evaluator *engine.Evaluator,
	cache cache.Cache,
	cacheTTL time.Duration,
) *EvaluationService {
	return &EvaluationService{
		priceLists: priceLists,
		evaluator:  evaluator,
		cache:      cache,
		cacheTTL:   cacheTTL,
	}
}

func (s *EvaluationService) Evaluate(ctx context.Context, evalCtx domain.EvaluationContext) (*domain.EvaluationResult, error) {
	key := s.cacheKey(evalCtx)

	raw, err := s.cache.Get(ctx, key)
	if err == nil {
		var result domain.EvaluationResult
		if jsonErr := json.Unmarshal(raw, &result); jsonErr == nil {
			result.CacheHit = true
			return &result, nil
		}
	}

	item, err := s.priceLists.GetItemBySKU(ctx, evalCtx.PriceListID, evalCtx.SKU)
	if err != nil {
		return nil, err
	}

	result, err := s.evaluator.Evaluate(ctx, item, &evalCtx)
	if err != nil {
		return nil, err
	}

	if data, jsonErr := json.Marshal(result); jsonErr == nil {
		_ = s.cache.Set(ctx, key, data, s.cacheTTL)
	}

	return result, nil
}

func (s *EvaluationService) cacheKey(evalCtx domain.EvaluationContext) string {
	attrs, _ := json.Marshal(struct {
		Client domain.ClientAttrs `json:"c"`
		Order  domain.OrderAttrs  `json:"o"`
	}{evalCtx.Client, evalCtx.Order})

	h := sha256.Sum256(attrs)
	return fmt.Sprintf("eval:%s:%s:%s", evalCtx.PriceListID, evalCtx.SKU, h[:4])
}
