package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gulmix/pricing-engine/internal/auth"
	"github.com/gulmix/pricing-engine/internal/cache"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/engine"
	"github.com/gulmix/pricing-engine/internal/repository"
	"go.uber.org/zap"
)

type Forecaster interface {
	Forecast(ctx context.Context, in domain.ForecastInput) (*domain.DemandForecast, error)
}

type EvaluationService struct {
	priceLists  repository.PriceListRepository
	evalLogs    repository.EvaluationRepository
	evaluator   *engine.Evaluator
	cache       cache.Cache
	cacheTTL    time.Duration
	forecaster  Forecaster
	forecastTTL int
	log         *zap.Logger
}

func NewEvaluationService(
	priceLists repository.PriceListRepository,
	evalLogs repository.EvaluationRepository,
	evaluator *engine.Evaluator,
	cache cache.Cache,
	cacheTTL time.Duration,
	forecaster Forecaster,
	forecastDays int,
	log *zap.Logger,
) *EvaluationService {
	return &EvaluationService{
		priceLists:  priceLists,
		evalLogs:    evalLogs,
		evaluator:   evaluator,
		cache:       cache,
		cacheTTL:    cacheTTL,
		forecaster:  forecaster,
		forecastTTL: forecastDays,
		log:         log,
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

	if pl, err := s.priceLists.GetByID(ctx, evalCtx.PriceListID); err == nil {
		result.Currency = pl.Currency
	}

	result.Forecast = s.tryForecast(ctx, evalCtx)

	if data, jsonErr := json.Marshal(result); jsonErr == nil {
		_ = s.cache.Set(ctx, key, data, s.cacheTTL)
	}

	s.logEvaluation(ctx, evalCtx, result)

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

func (s *EvaluationService) tryForecast(ctx context.Context, evalCtx domain.EvaluationContext) *domain.DemandForecast {
	if s.forecaster == nil {
		return nil
	}

	fcCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	fc, err := s.forecaster.Forecast(fcCtx, domain.ForecastInput{
		SKU:         evalCtx.SKU,
		Client:      evalCtx.Client,
		HorizonDays: s.forecastTTL,
	})
	if err != nil {
		s.log.Warn("demand forecast unavailable, degrading gracefully", zap.String("sku", evalCtx.SKU), zap.Error(err))
		return nil
	}

	return fc
}

func (s *EvaluationService) logEvaluation(ctx context.Context, evalCtx domain.EvaluationContext, result *domain.EvaluationResult) {
	if s.evalLogs == nil {
		return
	}

	entry := &domain.EvaluationLog{
		UserID:       auth.UserIDFromContext(ctx),
		PriceListID:  evalCtx.PriceListID,
		SKU:          evalCtx.SKU,
		BasePrice:    result.BasePrice,
		FinalPrice:   result.FinalPrice,
		Currency:     result.Currency,
		AppliedRules: result.AppliedRules,
		CacheHit:     false,
	}

	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		if err := s.evalLogs.Create(bgCtx, entry); err != nil {
			s.log.Warn("failed to log evaluation", zap.String("sku", entry.SKU), zap.Error(err))
		}
	}()
}

func (s *EvaluationService) RecentLogs(ctx context.Context, limit int) ([]*domain.EvaluationLog, error) {
	return s.evalLogs.List(ctx, limit)
}

func (s *EvaluationService) Stats(ctx context.Context) (*domain.EvaluationStats, error) {
	return s.evalLogs.Stats(ctx)
}
