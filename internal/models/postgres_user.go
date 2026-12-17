package models

import "time"

type PostgresUser struct {
	ID           int       `json:"id"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`       // Never expose password hash in JSON
	Balance      int64     `json:"balance"` // cents
	Profit       int64     `json:"profit"`  // realized gains, cents
	Loss         int64     `json:"loss"`    // realized losses, cents (zero or negative)
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type UserRegistration struct {
	Username string `json:"username" validate:"required,min=3,max=50"`
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=8"`
}

type UserLogin struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

type UserResponse struct {
	ID        int       `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Balance   int64     `json:"balance"` // cents
	Profit    int64     `json:"profit"`
	Loss      int64     `json:"loss"`
	CreatedAt time.Time `json:"created_at"`
}
