package auth

import (
	"context"

	"github.com/google/uuid"
)

type ctxKey struct{}

func WithUserID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

func UserIDFromContext(ctx context.Context) *uuid.UUID {
	id, ok := ctx.Value(ctxKey{}).(uuid.UUID)
	if !ok {
		return nil
	}
	return &id
}
