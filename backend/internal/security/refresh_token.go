package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

const refreshTokenRandomBytes = 32

var refreshTokenLength = base64.RawURLEncoding.EncodedLen(refreshTokenRandomBytes)

// GenerateRefreshToken creates a URL-safe, unpadded token from 32 random bytes.
func GenerateRefreshToken() (string, error) {
	randomBytes := make([]byte, refreshTokenRandomBytes)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", fmt.Errorf("generate refresh token: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(randomBytes), nil
}

// HashRefreshToken validates a generated refresh token and returns its SHA-256 hash.
func HashRefreshToken(rawToken string) ([sha256.Size]byte, error) {
	if len(rawToken) != refreshTokenLength {
		return [sha256.Size]byte{}, fmt.Errorf("invalid refresh token length: got %d, want %d", len(rawToken), refreshTokenLength)
	}

	decoded, err := base64.RawURLEncoding.DecodeString(rawToken)
	if err != nil {
		return [sha256.Size]byte{}, fmt.Errorf("decode refresh token: %w", err)
	}
	if len(decoded) != refreshTokenRandomBytes {
		return [sha256.Size]byte{}, fmt.Errorf("invalid decoded refresh token length: got %d, want %d", len(decoded), refreshTokenRandomBytes)
	}

	return sha256.Sum256([]byte(rawToken)), nil
}
