package app

import (
	"fmt"
	"os"
	"time"

	coreapp "github.com/yogayulanda/go-core/app"

	authv1 "github.com/yogayulanda/auth-service/gen/go/auth/v1"
	handlergrpc "github.com/yogayulanda/auth-service/internal/handler/grpc"
	"github.com/yogayulanda/auth-service/internal/repository"
	"github.com/yogayulanda/auth-service/internal/service"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// App is the service-level DI container.
// main.go reads exported fields to register handlers with go-core servers.
type App struct {
	AuthHandler authv1.AuthServiceServer
}

// New wires all layers in the required order:
//  1. Pull named DB from core platform
//  2. Wrap sql.DB → GORM
//  3. Init repository (implements domain.UserRepository)
//  4. Init service (business logic)
//  5. Init gRPC handler (proto ↔ domain mapping)
func New(core *coreapp.App) (*App, error) {
	// 1️⃣ Pull the named database connection from go-core.
	sqlDB := core.SQLByName("auth")
	if sqlDB == nil {
		return nil, fmt.Errorf("auth database not initialized")
	}

	// 2️⃣ Wrap sql.DB → GORM (MySQL driver; swap to sqlserver/postgres as needed).
	gormDB, err := gorm.Open(
		mysql.New(mysql.Config{
			Conn: sqlDB.DB,
		}),
		&gorm.Config{
			PrepareStmt: true,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("init gorm failed: %w", err)
	}

	// 3️⃣ Repository — implements domain.UserRepository.
	userRepo := repository.NewUserRepository(gormDB)

	// 4️⃣ JWT signing key.
	//
	// go-core's config.InternalJWTConfig is an RS256 *verifier* config
	// (fields: PublicKey, Issuer, Audience, Leeway). It has no signing-secret
	// field because go-core never issues tokens — it only verifies them.
	//
	// The auth service issues its own HS256 tokens, so the signing key is
	// sourced from a dedicated environment variable that sits outside the
	// go-core config schema.
	jwtSecret := os.Getenv("JWT_SIGNING_SECRET")
	if jwtSecret == "" {
		return nil, fmt.Errorf("JWT_SIGNING_SECRET environment variable is required")
	}
	jwtTTL := 24 * time.Hour // TODO: make configurable via JWT_TTL env var

	// 5️⃣ Service — pure business logic over the repository interface.
	authSvc := service.NewAuthService(
		userRepo,
		core.Logger(),
		jwtSecret,
		jwtTTL,
	)

	// 6️⃣ gRPC handler — proto ↔ domain mapping.
	authHandler := handlergrpc.NewAuthHandler(authSvc)

	return &App{
		AuthHandler: authHandler,
	}, nil
}
