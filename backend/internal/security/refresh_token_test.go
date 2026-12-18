package security

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
)

func TestGenerateRefreshToken(t *testing.T) {
	first, err := GenerateRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	second, err := GenerateRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("generated refresh tokens must be unique")
	}
	if len(first) != base64.RawURLEncoding.EncodedLen(refreshTokenRandomBytes) {
		t.Fatalf("token length = %d, want %d", len(first), base64.RawURLEncoding.EncodedLen(refreshTokenRandomBytes))
	}
	if strings.Contains(first, "=") {
		t.Fatal("refresh token must not contain base64 padding")
	}
	decoded, err := base64.RawURLEncoding.DecodeString(first)
	if err != nil || len(decoded) != refreshTokenRandomBytes {
		t.Fatalf("invalid generated token: decoded length=%d err=%v", len(decoded), err)
	}
}

func TestHashRefreshToken(t *testing.T) {
	const rawToken = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"
	want := sha256.Sum256([]byte(rawToken))
	got, err := HashRefreshToken(rawToken)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("hash = %x, want %x", got, want)
	}
}

func TestHashRefreshTokenRejectsMalformedTokens(t *testing.T) {
	for _, rawToken := range []string{
		"",
		"short",
		strings.Repeat("a", refreshTokenLength-1),
		strings.Repeat("a", refreshTokenLength-1) + "=",
		"!" + strings.Repeat("a", refreshTokenLength-1),
	} {
		t.Run(rawToken, func(t *testing.T) {
			got, err := HashRefreshToken(rawToken)
			if err == nil {
				t.Fatal("expected malformed token error")
			}
			if got != ([sha256.Size]byte{}) {
				t.Fatal("malformed token returned a non-zero hash")
			}
		})
	}
}
