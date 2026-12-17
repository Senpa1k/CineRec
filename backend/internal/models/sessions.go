package models

import "time"

type Session struct {
	ID        int        `json:"id"`
	UserID    int        `json:"user_id"`
	TokenHash [32]byte   `json:"-"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at"`
}
