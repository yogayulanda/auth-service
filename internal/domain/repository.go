package domain

import "context"

// UserRepository is the persistence contract for the auth domain.
// It is defined here (in the domain package) so the service layer
// depends only on domain types — never on infrastructure.
type UserRepository interface {
	// Create inserts a new user and returns the generated ID.
	Create(ctx context.Context, in CreateUserInput) (string, error)

	// FindByEmail returns the user with the given email, or
	// ErrUserNotFound if no record exists.
	FindByEmail(ctx context.Context, email string) (*User, error)

	// FindByID returns the user with the given ID, or
	// ErrUserNotFound if no record exists.
	FindByID(ctx context.Context, id string) (*User, error)
}

// CreateUserInput carries the data needed to persist a new user.
type CreateUserInput struct {
	Email        string
	PasswordHash string
}
