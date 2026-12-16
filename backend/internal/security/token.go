package security

import (
	"bytes"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const AccessTokenTTL = 15 * time.Minute

type TokenManager struct {
	secret []byte
}

type AccessClaims struct {
	TokenUse string `json:"token_use"`

	jwt.RegisteredClaims
}

func NewTokenManager(secret []byte) (*TokenManager, error) {
	if len(secret) < 32 {
		return nil, fmt.Errorf("JWT secret must be at least 32 bytes")
	}

	return &TokenManager{secret: bytes.Clone(secret)}, nil
}

func (m *TokenManager) IssueAccessToken(userID int) (string, error) {
	if userID <= 0 {
		return "", fmt.Errorf("invalid user ID")
	}

	now := time.Now()
	claims := AccessClaims{
		TokenUse: "access",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "cinerec",
			Subject:   strconv.Itoa(userID),
			Audience:  jwt.ClaimStrings{"cinerec-api"},
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(m.secret)
}

func (m *TokenManager) VerifyAccessToken(rawToken string) (int, error) {
	if len(rawToken) == 0 || len(rawToken) > 4096 {
		return 0, fmt.Errorf("invalid token length")
	}

	claims := &AccessClaims{}

	token, err := jwt.ParseWithClaims(
		rawToken,
		claims,
		func(token *jwt.Token) (any, error) {
			return m.secret, nil
		},
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuer("cinerec"),
		jwt.WithAudience("cinerec-api"),
		jwt.WithIssuedAt(),
	)
	if err != nil {
		return 0, fmt.Errorf("failed to parse token: %w", err)
	}

	if !token.Valid {
		return 0, fmt.Errorf("token is not valid")
	}

	if claims.TokenUse != "access" {
		return 0, fmt.Errorf("token is not valid")
	}

	if claims.IssuedAt == nil {
		return 0, fmt.Errorf("missing issued at")
	}

	userID, err := strconv.Atoi(claims.Subject)

	if err != nil || userID <= 0 {
		return 0, fmt.Errorf("invalid user ID")
	}

	return userID, nil
}
