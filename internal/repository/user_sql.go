package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/yogayulanda/auth-service/internal/domain"
	"gorm.io/gorm"
)

// userModel is the GORM DB model — intentionally separate from domain.User
// to decouple persistence schema from the domain contract.
type userModel struct {
	ID           string    `gorm:"column:id;primaryKey"`
	Email        string    `gorm:"column:email;uniqueIndex"`
	PasswordHash string    `gorm:"column:password_hash"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime"`
}

func (userModel) TableName() string {
	return "users"
}

type userRepository struct {
	db *gorm.DB
}

// NewUserRepository returns a domain.UserRepository backed by GORM.
func NewUserRepository(db *gorm.DB) domain.UserRepository {
	return &userRepository{db: db}
}

// Create inserts a new user row and returns the generated UUID.
func (r *userRepository) Create(
	ctx context.Context,
	in domain.CreateUserInput,
) (string, error) {
	id := uuid.NewString()
	m := userModel{
		ID:           id,
		Email:        in.Email,
		PasswordHash: in.PasswordHash,
		CreatedAt:    time.Now().UTC(),
	}
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		// Bubble up duplicate key errors — service layer maps to domain.ErrEmailAlreadyExists.
		return "", err
	}
	return id, nil
}

// FindByEmail looks up a user by email.
func (r *userRepository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	var m userModel
	if err := r.db.WithContext(ctx).First(&m, "email = ?", email).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return todomainUser(m), nil
}

// FindByID looks up a user by primary key.
func (r *userRepository) FindByID(ctx context.Context, id string) (*domain.User, error) {
	var m userModel
	if err := r.db.WithContext(ctx).First(&m, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return todomainUser(m), nil
}

// todomainUser maps the persistence model to the domain aggregate.
func todomainUser(m userModel) *domain.User {
	return &domain.User{
		ID:           m.ID,
		Email:        m.Email,
		PasswordHash: m.PasswordHash,
		CreatedAt:    m.CreatedAt,
	}
}
