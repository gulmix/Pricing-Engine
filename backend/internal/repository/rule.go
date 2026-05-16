package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/domain"
)

type RuleRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Rule, error)
	List(ctx context.Context, filter domain.RuleFilter) ([]*domain.Rule, error)
	Create(ctx context.Context, id domain.CreateRuleInput) (*domain.Rule, error)
	Update(ctx context.Context, id uuid.UUID, in domain.UpdateRuleInput) (*domain.Rule, error)
	Delete(ctx context.Context, id uuid.UUID) error
}
