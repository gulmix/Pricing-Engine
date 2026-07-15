package repository

import (
	"context"

	"github.com/gulmix/pricing-engine/internal/domain"
)

type EvaluationRepository interface {
	Create(ctx context.Context, log *domain.EvaluationLog) error
	List(ctx context.Context, limit int) ([]*domain.EvaluationLog, error)
	Stats(ctx context.Context) (*domain.EvaluationStats, error)
}
