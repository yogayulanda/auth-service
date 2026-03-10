package grpc

import (
	"context"
	"errors"
	"strings"

	authv1 "github.com/yogayulanda/auth-service/gen/go/auth/v1"
	"github.com/yogayulanda/auth-service/internal/domain"
	"github.com/yogayulanda/auth-service/internal/service"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Handler implements authv1.AuthServiceServer.
// It owns proto ↔ domain mapping and input validation.
// Business logic lives entirely in service.AuthService.
type Handler struct {
	authv1.UnimplementedAuthServiceServer
	service *service.AuthService
}

// NewAuthHandler constructs the gRPC handler and returns the interface type.
func NewAuthHandler(s *service.AuthService) authv1.AuthServiceServer {
	return &Handler{service: s}
}

// ─────────────────────────────────────────────────────────────────────────────
// Signup
// ─────────────────────────────────────────────────────────────────────────────

func (h *Handler) Signup(
	ctx context.Context,
	req *authv1.SignupRequest,
) (*authv1.SignupResponse, error) {
	if strings.TrimSpace(req.Email) == "" {
		return nil, grpcstatus.Error(codes.InvalidArgument, "email is required")
	}
	if strings.TrimSpace(req.Password) == "" {
		return nil, grpcstatus.Error(codes.InvalidArgument, "password is required")
	}

	user, err := h.service.Signup(ctx, req.Email, req.Password)
	if err != nil {
		if errors.Is(err, domain.ErrEmailAlreadyExists) {
			return nil, grpcstatus.Error(codes.AlreadyExists, "email already registered")
		}
		return nil, grpcstatus.Error(codes.Internal, "signup failed")
	}

	return &authv1.SignupResponse{
		Id:    user.ID,
		Email: user.Email,
	}, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Login
// ─────────────────────────────────────────────────────────────────────────────

func (h *Handler) Login(
	ctx context.Context,
	req *authv1.LoginRequest,
) (*authv1.LoginResponse, error) {
	if strings.TrimSpace(req.Email) == "" {
		return nil, grpcstatus.Error(codes.InvalidArgument, "email is required")
	}
	if strings.TrimSpace(req.Password) == "" {
		return nil, grpcstatus.Error(codes.InvalidArgument, "password is required")
	}

	token, err := h.service.Login(ctx, req.Email, req.Password)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidCredentials) {
			return nil, grpcstatus.Error(codes.Unauthenticated, "invalid email or password")
		}
		return nil, grpcstatus.Error(codes.Internal, "login failed")
	}

	return &authv1.LoginResponse{
		AccessToken: token,
		TokenType:   "Bearer",
	}, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Me
// ─────────────────────────────────────────────────────────────────────────────

func (h *Handler) Me(
	ctx context.Context,
	req *authv1.MeRequest,
) (*authv1.MeResponse, error) {
	// The JWT interceptor (go-core) injects the authenticated user_id into
	// the incoming gRPC metadata under the key "x-user-id".
	// Extract it from context metadata here.
	userID, ok := userIDFromContext(ctx)
	if !ok || userID == "" {
		return nil, grpcstatus.Error(codes.Unauthenticated, "missing authentication")
	}

	user, err := h.service.Me(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, grpcstatus.Error(codes.NotFound, "user not found")
		}
		return nil, grpcstatus.Error(codes.Internal, "failed to fetch user")
	}

	return &authv1.MeResponse{
		User: toProtoUser(user),
	}, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Mapping helpers
// ─────────────────────────────────────────────────────────────────────────────

func toProtoUser(u *domain.User) *authv1.User {
	return &authv1.User{
		Id:        u.ID,
		Email:     u.Email,
		CreatedAt: timestamppb.New(u.CreatedAt),
	}
}

// userIDFromContext reads the authenticated user ID injected by go-core's
// JWT interceptor into the gRPC incoming metadata (key: "x-user-id").
func userIDFromContext(ctx context.Context) (string, bool) {
	// go-core stores the JWT subject as a context value under "user_id" key
	// after the auth interceptor validates the Bearer token.
	type contextKey string
	const key contextKey = "user_id"
	v, ok := ctx.Value(key).(string)
	return v, ok && v != ""
}
