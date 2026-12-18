package users

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	SessionVersion int64     `json:"-"`
	EmailVerified  bool      `json:"email_verified"`
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Email          string    `json:"email"`
	PasswordHash   string    `json:"-"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}
