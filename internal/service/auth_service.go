package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/yogayulanda/auth-service/internal/domain"
	"github.com/yogayulanda/go-core/logger"
	"golang.org/x/crypto/bcrypt"
)

// AuthService contains the business logic for authentication.
// It depends only on the domain.UserRepository interface — no proto, no HTTP.
type AuthService struct {
	repo      domain.UserRepository
	log       logger.Logger
	jwtSecret []byte
	jwtTTL    time.Duration
}

func NewAuthService(
	repo domain.UserRepository,
	log logger.Logger,
	jwtSecret string,
	jwtTTL time.Duration,
) *AuthService {
	return &AuthService{
		repo:      repo,
		log:       log,
		jwtSecret: []byte(jwtSecret),
		jwtTTL:    jwtTTL,
	}
}

// Signup creates a new user account.
// Returns domain.ErrEmailAlreadyExists when the email is already taken.
func (s *AuthService) Signup(ctx context.Context, email, password string) (*domain.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))

	// Check for duplicate email before hashing (fast path).
	existing, err := s.repo.FindByEmail(ctx, email)
	if err != nil && !errors.Is(err, domain.ErrUserNotFound) {
		return nil, fmt.Errorf("lookup failed: %w", err)
	}
	if existing != nil {
		return nil, domain.ErrEmailAlreadyExists
	}

	// Hash password with bcrypt (cost 12 is a reasonable default).
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	id, err := s.repo.Create(ctx, domain.CreateUserInput{
		Email:        email,
		PasswordHash: string(hash),
	})
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}

	return &domain.User{ID: id, Email: email, CreatedAt: time.Now().UTC()}, nil
}

// Login verifies credentials and returns a signed JWT access token.
// Returns domain.ErrInvalidCredentials on email-not-found or wrong password.
func (s *AuthService) Login(ctx context.Context, email, password string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))

	user, err := s.repo.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return "", domain.ErrInvalidCredentials
		}
		return "", fmt.Errorf("find user: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return "", domain.ErrInvalidCredentials
	}

	token, err := s.issueJWT(user.ID)
	if err != nil {
		return "", fmt.Errorf("issue token: %w", err)
	}
	return token, nil
}

// Me returns the authenticated user by ID.
// The caller (handler) is responsible for extracting user_id from the JWT claims.
func (s *AuthService) Me(ctx context.Context, userID string) (*domain.User, error) {
	user, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return user, nil
}

// issueJWT mints a signed HS256 token with sub, iat, and exp claims.
func (s *AuthService) issueJWT(userID string) (string, error) {
	now := time.Now().UTC()
	claims := jwt.MapClaims{
		"sub": userID,
		"iat": now.Unix(),
		"exp": now.Add(s.jwtTTL).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.jwtSecret)
}
