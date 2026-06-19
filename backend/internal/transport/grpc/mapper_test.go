package grpc

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"google.golang.org/protobuf/types/known/timestamppb"

	pricingpb "github.com/gulmix/pricing-engine/api/proto/pricing"
	"github.com/gulmix/pricing-engine/internal/domain"
)

func TestReqToDomain_HappyPath(t *testing.T) {
	plID := uuid.New()
	clientID := uuid.New()
	at := time.Date(2026, 6, 19, 10, 0, 0, 0, time.UTC)

	in := &pricingpb.EvalRequest{
		PriceListId: plID.String(),
		Sku:         "ABC-1",
		Client: &pricingpb.ClientAttrs{
			Id:           clientID.String(),
			Segment:      "vip",
			TenureMonths: 12,
			AnnualVolume: 1000.5,
		},
		Order: &pricingpb.OrderAttrs{
			Total:     "199.99",
			LineCount: 3,
		},
		At: timestamppb.New(at),
	}

	got, err := reqToDomain(in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.PriceListID != plID {
		t.Errorf("PriceListID = %v, want %v", got.PriceListID, plID)
	}
	if got.SKU != "ABC-1" {
		t.Errorf("SKU = %q, want %q", got.SKU, "ABC-1")
	}
	if got.Client.ID != clientID {
		t.Errorf("Client.ID = %v, want %v", got.Client.ID, clientID)
	}
	if got.Client.Segment != "vip" || got.Client.TenureMonths != 12 || got.Client.AnnualVolume != 1000.5 {
		t.Errorf("Client mapped wrong: %+v", got.Client)
	}
	if !got.Order.Total.Equal(decimal.RequireFromString("199.99")) {
		t.Errorf("Order.Total = %s, want 199.99", got.Order.Total)
	}
	if got.Order.LineCount != 3 {
		t.Errorf("Order.LineCount = %d, want 3", got.Order.LineCount)
	}
	if !got.At.Equal(at) {
		t.Errorf("At = %v, want %v", got.At, at)
	}
}

func TestReqToDomain_EmptyClientID(t *testing.T) {
	in := &pricingpb.EvalRequest{
		PriceListId: uuid.New().String(),
		Sku:         "ABC",
		Client:      &pricingpb.ClientAttrs{Id: ""},
	}
	got, err := reqToDomain(in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Client.ID != uuid.Nil {
		t.Errorf("Client.ID = %v, want uuid.Nil", got.Client.ID)
	}
}

func TestReqToDomain_EmptyTotalIsZero(t *testing.T) {
	in := &pricingpb.EvalRequest{
		PriceListId: uuid.New().String(),
		Sku:         "ABC",
		Order:       &pricingpb.OrderAttrs{Total: ""},
	}
	got, err := reqToDomain(in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Order.Total.IsZero() {
		t.Errorf("Order.Total = %s, want 0", got.Order.Total)
	}
}

func TestReqToDomain_NilAtDefaultsToNow(t *testing.T) {
	in := &pricingpb.EvalRequest{
		PriceListId: uuid.New().String(),
		Sku:         "ABC",
	}
	before := time.Now()
	got, err := reqToDomain(in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.At.Before(before) || got.At.After(time.Now()) {
		t.Errorf("At = %v, expected ~now", got.At)
	}
}

func TestReqToDomain_Errors(t *testing.T) {
	tests := []struct {
		name string
		in   *pricingpb.EvalRequest
	}{
		{
			name: "bad price_list_id",
			in:   &pricingpb.EvalRequest{PriceListId: "not-a-uuid", Sku: "ABC"},
		},
		{
			name: "bad client.id",
			in: &pricingpb.EvalRequest{
				PriceListId: uuid.New().String(),
				Sku:         "ABC",
				Client:      &pricingpb.ClientAttrs{Id: "not-a-uuid"},
			},
		},
		{
			name: "bad total",
			in: &pricingpb.EvalRequest{
				PriceListId: uuid.New().String(),
				Sku:         "ABC",
				Order:       &pricingpb.OrderAttrs{Total: "abc"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := reqToDomain(tt.in); err == nil {
				t.Errorf("expected error, got nil")
			}
		})
	}
}

func TestResultToProto(t *testing.T) {
	ruleID := uuid.New()
	r := &domain.EvaluationResult{
		BasePrice:  decimal.RequireFromString("100"),
		FinalPrice: decimal.RequireFromString("90.50"),
		Currency:   "USD",
		AppliedRules: []domain.AppliedRule{
			{
				RuleID:   ruleID,
				Name:     "vip discount",
				Priority: 10,
				Delta:    decimal.RequireFromString("-9.50"),
			},
		},
		CacheHit: true,
	}

	got := resultToProto(r)
	if got.GetBasePrice() != "100" {
		t.Errorf("BasePrice = %q, want 100", got.GetBasePrice())
	}
	if got.GetFinalPrice() != "90.5" {
		t.Errorf("FinalPrice = %q, want 90.5", got.GetFinalPrice())
	}
	if got.GetCurrency() != "USD" {
		t.Errorf("Currency = %q, want USD", got.GetCurrency())
	}
	if !got.GetCacheHit() {
		t.Errorf("CacheHit = false, want true")
	}
	if len(got.GetAppliedRules()) != 1 {
		t.Fatalf("AppliedRules len = %d, want 1", len(got.GetAppliedRules()))
	}
	ar := got.GetAppliedRules()[0]
	if ar.GetRuleId() != ruleID.String() || ar.GetName() != "vip discount" ||
		ar.GetPriority() != 10 || ar.GetDelta() != "-9.5" {
		t.Errorf("AppliedRule mapped wrong: %+v", ar)
	}
}

func TestOrZero(t *testing.T) {
	if orZero("") != "0" {
		t.Errorf(`orZero("") = %q, want "0"`, orZero(""))
	}
	if orZero("5") != "5" {
		t.Errorf(`orZero("5") = %q, want "5"`, orZero("5"))
	}
}
