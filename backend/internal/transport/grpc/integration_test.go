package grpc

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	pricingpb "github.com/gulmix/pricing-engine/api/proto/pricing"
	"github.com/gulmix/pricing-engine/internal/cache"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/engine"
	"github.com/gulmix/pricing-engine/internal/repository"
	"github.com/gulmix/pricing-engine/internal/service"
)

type mapCache struct{ m map[string][]byte }

func (c *mapCache) Get(_ context.Context, key string) ([]byte, error) {
	if v, ok := c.m[key]; ok {
		return v, nil
	}
	return nil, cache.ErrCacheMiss
}

func (c *mapCache) Set(_ context.Context, key string, val []byte, _ time.Duration) error {
	c.m[key] = val
	return nil
}

func (c *mapCache) Del(_ context.Context, key string) error { delete(c.m, key); return nil }

func (c *mapCache) DelByPrefix(_ context.Context, _ string) error { return nil }

type fakePLRepo struct {
	repository.PriceListRepository
	items map[string]*domain.PriceListItem
}

func (f *fakePLRepo) GetItemBySKU(_ context.Context, _ uuid.UUID, sku string) (*domain.PriceListItem, error) {
	if it, ok := f.items[sku]; ok {
		return it, nil
	}
	return nil, domain.ErrNotFound
}

func (f *fakePLRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.PriceList, error) {
	return &domain.PriceList{ID: id, Currency: "USD"}, nil
}

type fakeRuleRepo struct {
	repository.RuleRepository
}

func (f *fakeRuleRepo) List(_ context.Context, _ domain.RuleFilter) ([]*domain.Rule, error) {
	return nil, nil
}

func newTestClient(t *testing.T, svc *service.EvaluationService) pricingpb.PricingServiceClient {
	t.Helper()

	lis := bufconn.Listen(1024 * 1024)
	s := grpc.NewServer()
	pricingpb.RegisterPricingServiceServer(s, NewPricingHandler(svc))

	go func() {
		if err := s.Serve(lis); err != nil {
			t.Logf("server exited: %v", err)
		}
	}()
	t.Cleanup(s.Stop)

	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	return pricingpb.NewPricingServiceClient(conn)
}

func newTestService(items map[string]*domain.PriceListItem) *service.EvaluationService {
	evaluator := engine.NewEvaluator(&fakeRuleRepo{})
	return service.NewEvaluationService(
		&fakePLRepo{items: items},
		nil,
		evaluator,
		&mapCache{m: map[string][]byte{}},
		time.Minute,
		nil,
		30,
		zap.NewNop(),
	)
}

func TestEvaluatePrice_HappyPathAndCacheHit(t *testing.T) {
	plID := uuid.New()
	svc := newTestService(map[string]*domain.PriceListItem{
		"ABC": {
			ID:          uuid.New(),
			PriceListID: plID,
			SKU:         "ABC",
			BasePrice:   decimal.RequireFromString("100"),
		},
	})
	client := newTestClient(t, svc)

	req := &pricingpb.EvalRequest{PriceListId: plID.String(), Sku: "ABC"}

	resp, err := client.EvaluatePrice(context.Background(), req)
	if err != nil {
		t.Fatalf("EvaluatePrice: %v", err)
	}
	if resp.GetBasePrice() != "100" || resp.GetFinalPrice() != "100" {
		t.Errorf("prices = base %q final %q, want 100/100", resp.GetBasePrice(), resp.GetFinalPrice())
	}
	if resp.GetCacheHit() {
		t.Errorf("first call: cache_hit = true, want false")
	}

	resp2, err := client.EvaluatePrice(context.Background(), req)
	if err != nil {
		t.Fatalf("EvaluatePrice (2): %v", err)
	}
	if !resp2.GetCacheHit() {
		t.Errorf("second call: cache_hit = false, want true")
	}
}

func TestEvaluatePrice_NotFound(t *testing.T) {
	svc := newTestService(map[string]*domain.PriceListItem{})
	client := newTestClient(t, svc)

	_, err := client.EvaluatePrice(context.Background(), &pricingpb.EvalRequest{
		PriceListId: uuid.New().String(),
		Sku:         "MISSING",
	})
	if status.Code(err) != codes.NotFound {
		t.Errorf("code = %v, want NotFound", status.Code(err))
	}
}

func TestEvaluatePrice_InvalidUUID(t *testing.T) {
	svc := newTestService(map[string]*domain.PriceListItem{})
	client := newTestClient(t, svc)

	_, err := client.EvaluatePrice(context.Background(), &pricingpb.EvalRequest{
		PriceListId: "not-a-uuid",
		Sku:         "ABC",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("code = %v, want InvalidArgument", status.Code(err))
	}
}
