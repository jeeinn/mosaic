package models

import (
	"context"
	"time"

	"go.laravel.com/auth"
)

// User is the Laravel Go auth session persistence model (ID uses prefixed ULID usr_<26 chars>).
type User struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	Password        string     `json:"-"`
	Locale          string     `json:"locale"`
	Timezone        string     `json:"timezone"`
	Appearance      string     `json:"appearance"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	RememberToken   *string    `json:"-"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

var _ auth.Authenticatable = User{}

func (u User) AuthIdentifier() string {
	return u.ID
}

func (u User) AuthPassword() string {
	return u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
