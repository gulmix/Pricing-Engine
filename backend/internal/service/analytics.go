package service

import (
	"context"
	"errors"

	"github.com/gulmix/pricing-engine/internal/domain"
)

var ErrForecastUnavailable = errors.New("forecast service unavailable")

type AnalyticsService struct {
	forecaster Forecaster
}

func NewAnalyticsService(f Forecaster) *AnalyticsService {
	return &AnalyticsService{forecaster: f}
}

func (s *AnalyticsService) Forecast(ctx context.Context, in domain.ForecastInput) (*domain.DemandForecast, error) {
	if s.forecaster == nil {
		return nil, ErrForecastUnavailable
	}

	fc, err := s.forecaster.Forecast(ctx, in)
	if err != nil {
		return nil, errors.Join(ErrForecastUnavailable, err)
	}
	return fc, nil
}
