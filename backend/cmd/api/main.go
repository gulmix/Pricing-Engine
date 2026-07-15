package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"syscall"

	"github.com/gulmix/pricing-engine/internal/auth"
	"github.com/gulmix/pricing-engine/internal/cache/redis"
	"github.com/gulmix/pricing-engine/internal/config"
	"github.com/gulmix/pricing-engine/internal/engine"
	"github.com/gulmix/pricing-engine/internal/forecast"
	"github.com/gulmix/pricing-engine/internal/repository/postgres"
	"github.com/gulmix/pricing-engine/internal/service"
	grpct "github.com/gulmix/pricing-engine/internal/transport/grpc"
	transport "github.com/gulmix/pricing-engine/internal/transport/http"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	log, err := zap.NewProduction()
	if err != nil {
		log.Fatal("logger init failed", zap.Error(err))
	}
	defer log.Sync()

	poolCfg, err := pgxpool.ParseConfig(cfg.Postgres.DSN)
	if err != nil {
		log.Fatal("postgres config", zap.Error(err))
	}
	poolCfg.MaxConns = cfg.Postgres.MaxConns

	pool, err := pgxpool.NewWithConfig(context.Background(), poolCfg)
	if err != nil {
		log.Fatal("postgres connect", zap.Error(err))
	}
	defer pool.Close()

	redisClient := redis.New(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB)

	plRepo := postgres.NewPriceListRepo(pool)
	ruleRepo := postgres.NewRuleRepo(pool)
	userRepo := postgres.NewUserRepo(pool)
	evalRepo := postgres.NewEvaluationRepo(pool)

	evaluator := engine.NewEvaluator(ruleRepo)
	tokenManager := auth.NewTokenManager(cfg.JWT.Secret, cfg.JWT.AccessTTL, cfg.JWT.RefreshTTL)

	var forecaster service.Forecaster
	if cfg.ML.Enabled {
		forecaster = forecast.NewClient(cfg.ML.BaseURL, cfg.ML.Timeout)
	}

	plSvc := service.NewPriceListService(plRepo, redisClient)
	ruleSvc := service.NewRuleService(ruleRepo, redisClient)
	evalSvc := service.NewEvaluationService(plRepo, evalRepo, evaluator, redisClient, cfg.Evaluation.CacheTTL, forecaster, cfg.ML.HorizonDays, log)
	authSvc := service.NewAuthService(userRepo, tokenManager, redisClient)
	analyticsSvc := service.NewAnalyticsService(forecaster)

	router := transport.NewRouter(log, tokenManager, authSvc, plSvc, ruleSvc, evalSvc, analyticsSvc)

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.HTTP.Port),
		Handler:      router,
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	grpcHandler := grpct.NewPricingHandler(evalSvc)
	grpcSrv, err := grpct.NewServer(fmt.Sprintf(":%d", cfg.GRPC.Port), grpcHandler, log)
	if err != nil {
		log.Fatal("grpc listen", zap.Error(err))
	}

	go func() {
		log.Info("http server started", zap.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("http server error", zap.Error(err))
		}
	}()

	go func() {
		log.Info("grpc server started", zap.String("addr", grpcSrv.Addr()))
		if err := grpcSrv.Serve(); err != nil {
			log.Fatal("grpc server error", zap.Error(err))
		}
	}()

	<-ctx.Done()
	log.Info("shutting down...")

	shutCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()

	grpcSrv.GracefulStop()
	if err := srv.Shutdown(shutCtx); err != nil {
		log.Error("http shutdown error", zap.Error(err))
	}
}
