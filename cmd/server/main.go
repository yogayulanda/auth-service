package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	coreapp "github.com/yogayulanda/go-core/app"
	coreconfig "github.com/yogayulanda/go-core/config"
	coremigration "github.com/yogayulanda/go-core/migration"
	coreserver "github.com/yogayulanda/go-core/server"
	coregateway "github.com/yogayulanda/go-core/server/gateway"
	coregrpc "github.com/yogayulanda/go-core/server/grpc"

	authv1 "github.com/yogayulanda/auth-service/gen/go/auth/v1"
	serviceapp "github.com/yogayulanda/auth-service/internal/app"

	_ "github.com/go-sql-driver/mysql"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/yogayulanda/go-core/logger"
	"google.golang.org/grpc"
)

func main() {
	// ─────────────────────────────────────────────────────────────────────────
	// 1. Context — graceful shutdown on Ctrl+C / SIGTERM
	// ─────────────────────────────────────────────────────────────────────────
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// ─────────────────────────────────────────────────────────────────────────
	// 2. Config — loads .env for local development, respects env vars in prod
	// ─────────────────────────────────────────────────────────────────────────
	cfg, err := coreconfig.Load(
		coreconfig.WithDotEnv(".env"),
	)
	if err != nil {
		panic(err)
	}
	if err := cfg.Validate(); err != nil {
		panic(err)
	}

	// ─────────────────────────────────────────────────────────────────────────
	// 3. Migrations — auto-run pending SQL migrations on startup
	// ─────────────────────────────────────────────────────────────────────────
	if err := coremigration.AutoRunUp(cfg); err != nil {
		panic(err)
	}

	// ─────────────────────────────────────────────────────────────────────────
	// 4. Core platform — logger, DB pool, Redis, Kafka, lifecycle, tracing
	// ─────────────────────────────────────────────────────────────────────────
	core, err := coreapp.New(ctx, cfg)
	if err != nil {
		panic(err)
	}

	// ─────────────────────────────────────────────────────────────────────────
	// 5. Service container — wires repo → service → handler
	// ─────────────────────────────────────────────────────────────────────────
	svcApp, err := serviceapp.New(core)
	if err != nil {
		panic(err)
	}

	// ─────────────────────────────────────────────────────────────────────────
	// 6. gRPC server — standard interceptor chain from go-core
	// ─────────────────────────────────────────────────────────────────────────
	grpcServer, err := coregrpc.New(core)
	if err != nil {
		panic(err)
	}

	grpcServer.Register(func(s *grpc.Server) {
		authv1.RegisterAuthServiceServer(s, svcApp.AuthHandler)
	})

	// ─────────────────────────────────────────────────────────────────────────
	// 7. HTTP gateway — grpc-gateway reverse-proxy over the same handler
	// ─────────────────────────────────────────────────────────────────────────
	gatewayServer, err := coregateway.New(
		core,
		func(ctx context.Context, mux *runtime.ServeMux) error {
			return authv1.RegisterAuthServiceHandlerServer(ctx, mux, svcApp.AuthHandler)
		},
	)
	if err != nil {
		panic(err)
	}

	// Log all exposed endpoints derived from the proto file descriptor.
	httpEndpoints, grpcMethods := coreserver.DescribeFromProto(
		authv1.File_proto_auth_v1_auth_proto,
		true,
	)

	core.Logger().Info(context.Background(), "available endpoints",
		logger.Field{Key: "http_endpoints", Value: httpEndpoints},
		logger.Field{Key: "grpc_methods", Value: grpcMethods},
		logger.Field{Key: "http_port", Value: cfg.HTTP.Port},
		logger.Field{Key: "grpc_port", Value: cfg.GRPC.Port},
	)

	// Log startup readiness asynchronously (polls TCP / /health).
	go coreserver.LogStartupReadiness(
		ctx,
		core.Logger(),
		cfg.GRPC.Port,
		cfg.HTTP.Port,
		10*time.Second,
		cfg.HTTP.TLSEnabled,
	)

	// Block until shutdown — all components drained by lifecycle hooks.
	if err := coreserver.Run(ctx, core, grpcServer, gatewayServer); err != nil {
		panic(err)
	}
}
