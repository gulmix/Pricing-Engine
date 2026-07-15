package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/gulmix/pricing-engine/internal/cache"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/engine"
	"github.com/gulmix/pricing-engine/internal/repository"
)

type fakeForecaster struct{ fail bool }

func (f fakeForecaster) Forecast(ctx context.Context, in domain.ForecastInput) (*domain.DemandForecast, error) {
	if f.fail {
		return nil, errors.New("ml down")
	}
	return &domain.DemandForecast{PredictedDemand: 42, Model: "trained"}, nil
}

type fakePriceLists struct {
	repository.PriceListRepository
	item *domain.PriceListItem
}

func (f fakePriceLists) GetItemBySKU(ctx context.Context, priceListID uuid.UUID, sku string) (*domain.PriceListItem, error) {
	return f.item, nil
}

func (f fakePriceLists) GetByID(ctx context.Context, id uuid.UUID) (*domain.PriceList, error) {
	return &domain.PriceList{ID: id, Currency: "USD"}, nil
}

type fakeRules struct {
	repository.RuleRepository
}

func (f fakeRules) List(ctx context.Context, filter domain.RuleFilter) ([]*domain.Rule, error) {
	return nil, nil
}

type noopCache struct{}

func (noopCache) Get(ctx context.Context, key string) ([]byte, error) { return nil, cache.ErrCacheMiss }
func (noopCache) Set(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	return nil
}
func (noopCache) Del(ctx context.Context, key string) error            { return nil }
func (noopCache) DelByPrefix(ctx context.Context, prefix string) error { return nil }

var testEvalCtx = domain.EvaluationContext{
	PriceListID: uuid.New(),
	SKU:         "SKU-1",
	Client:      domain.ClientAttrs{Segment: "gold"},
}

func newTestEvalSvc(t *testing.T, fc Forecaster) *EvaluationService {
	t.Helper()

	prices := fakePriceLists{item: &domain.PriceListItem{
		ID:          uuid.New(),
		PriceListID: testEvalCtx.PriceListID,
		SKU:         testEvalCtx.SKU,
		BasePrice:   decimal.NewFromInt(100),
	}}
	evaluator := engine.NewEvaluator(fakeRules{})

	return NewEvaluationService(
		prices,
		nil,
		evaluator,
		noopCache{},
		time.Minute,
		fc,
		7,
		zap.NewNop(),
	)
}

func TestEvaluate_MLDown_Degrades(t *testing.T) {
	svc := newTestEvalSvc(t, fakeForecaster{fail: true})
	res, err := svc.Evaluate(context.Background(), testEvalCtx)
	require.NoError(t, err)
	require.Nil(t, res.Forecast)
}

func TestEvaluate_MLUp_AttachesForecast(t *testing.T) {
	svc := newTestEvalSvc(t, fakeForecaster{fail: false})
	res, err := svc.Evaluate(context.Background(), testEvalCtx)
	require.NoError(t, err)
	require.NotNil(t, res.Forecast)
	require.Equal(t, 42.0, res.Forecast.PredictedDemand)
}
