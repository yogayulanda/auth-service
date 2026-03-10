package domain

import "time"

// User is the aggregate root for the auth domain.
type User struct {
	ID           string
	Email        string
	PasswordHash string
	CreatedAt    time.Time
}
