package grpc

import (
	"context"

	pricingpb "github.com/gulmix/pricing-engine/api/proto/pricing"
	"github.com/gulmix/pricing-engine/internal/service"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type PricingHandler struct {
	pricingpb.UnimplementedPricingServiceServer
	svc *service.EvaluationService
}

func NewPricingHandler(svc *service.EvaluationService) *PricingHandler {
	return &PricingHandler{svc: svc}
}

func (h *PricingHandler) EvaluatePrice(ctx context.Context, in *pricingpb.EvalRequest) (*pricingpb.EvalResponse, error) {
	evalCtx, err := reqToDomain(in)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	result, err := h.svc.Evaluate(ctx, evalCtx)
	if err != nil {
		return nil, toGRPCError(err)
	}

	return resultToProto(result), nil
}
