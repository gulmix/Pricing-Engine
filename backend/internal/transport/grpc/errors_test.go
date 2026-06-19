package grpc

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/gulmix/pricing-engine/internal/domain"
)

func TestToGRPCError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want codes.Code
	}{
		{"not found", domain.ErrNotFound, codes.NotFound},
		{"wrapped not found", fmt.Errorf("get item: %w", domain.ErrNotFound), codes.NotFound},
		{"canceled", context.Canceled, codes.Canceled},
		{"deadline", context.DeadlineExceeded, codes.DeadlineExceeded},
		{"other", errors.New("boom"), codes.Internal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toGRPCError(tt.err)
			if status.Code(got) != tt.want {
				t.Errorf("code = %v, want %v", status.Code(got), tt.want)
			}
		})
	}
}

func TestToGRPCError_InternalHidesDetails(t *testing.T) {
	got := toGRPCError(errors.New("secret db dsn leaked"))
	if msg := status.Convert(got).Message(); msg != "internal error" {
		t.Errorf("message = %q, want %q (must not leak internals)", msg, "internal error")
	}
}
