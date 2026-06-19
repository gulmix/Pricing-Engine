package grpc

import (
	"net"

	pricingpb "github.com/gulmix/pricing-engine/api/proto/pricing"
	"github.com/gulmix/pricing-engine/internal/transport/grpc/interceptor"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

type Server struct {
	grpc *grpc.Server
	lis  net.Listener
	log  *zap.Logger
}

func NewServer(addr string, h *PricingHandler, log *zap.Logger) (*Server, error) {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}

	s := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptor.Recovery(log),
			interceptor.Logging(log),
		),
	)

	pricingpb.RegisterPricingServiceServer(s, h)

	hsrv := health.NewServer()
	grpc_health_v1.RegisterHealthServer(s, hsrv)
	hsrv.SetServingStatus("pricing.v1.PricingService", grpc_health_v1.HealthCheckResponse_SERVING)

	reflection.Register(s)

	return &Server{grpc: s, lis: lis, log: log}, nil
}

func (s *Server) Serve() error  { return s.grpc.Serve(s.lis) }
func (s *Server) GracefulStop() { s.grpc.GracefulStop() }
func (s *Server) Addr() string  { return s.lis.Addr().String() }
