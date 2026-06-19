package grpc

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	pricingpb "github.com/gulmix/pricing-engine/api/proto/pricing"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/shopspring/decimal"
)

func reqToDomain(in *pricingpb.EvalRequest) (domain.EvaluationContext, error) {
	plID, err := uuid.Parse(in.GetPriceListId())
	if err != nil {
		return domain.EvaluationContext{}, fmt.Errorf("price_list_id: %w", err)
	}

	var clientID uuid.UUID
	if s := in.GetClient().GetId(); s != "" {
		if clientID, err = uuid.Parse(s); err != nil {
			return domain.EvaluationContext{}, fmt.Errorf("client.id: %w", err)
		}
	}
	total, err := decimal.NewFromString(orZero(in.GetOrder().GetTotal()))
	if err != nil {
		return domain.EvaluationContext{}, fmt.Errorf("order.total: %w", err)
	}
	at := time.Now()
	if in.GetAt() != nil {
		at = in.GetAt().AsTime()
	}
	return domain.EvaluationContext{
		PriceListID: plID,
		SKU:         in.GetSku(),
		Client: domain.ClientAttrs{
			ID:           clientID,
			Segment:      in.GetClient().GetSegment(),
			TenureMonths: int(in.GetClient().GetTenureMonths()),
			AnnualVolume: in.GetClient().GetAnnualVolume(),
		},
		Order: domain.OrderAttrs{
			Total:     total,
			LineCount: int(in.GetOrder().GetLineCount()),
		},
		At: at,
	}, nil
}

func resultToProto(r *domain.EvaluationResult) *pricingpb.EvalResponse {
	rules := make([]*pricingpb.AppliedRule, 0, len(r.AppliedRules))
	for _, ar := range r.AppliedRules {
		rules = append(rules, &pricingpb.AppliedRule{
			RuleId:   ar.RuleID.String(),
			Name:     ar.Name,
			Priority: int32(ar.Priority),
			Delta:    ar.Delta.String(),
		})
	}
	return &pricingpb.EvalResponse{
		BasePrice:    r.BasePrice.String(),
		FinalPrice:   r.FinalPrice.String(),
		Currency:     r.Currency,
		AppliedRules: rules,
		CacheHit:     r.CacheHit,
	}
}

func orZero(s string) string {
	if s == "" {
		return "0"
	}
	return s
}
