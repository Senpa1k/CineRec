package security

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestNewTokenManagerSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	for _, n := range []int{0, 1, 31} {
		if m, err := NewTokenManager(make([]byte, n)); err == nil || m != nil {
			t.Fatalf("accepted key of length %d", n)
		}
	}
	for _, n := range []int{32, 64} {
		secret := bytes.Repeat([]byte{0x42}, n)
		m, err := NewTokenManager(secret)
		if err != nil {
			t.Fatal(err)
		}
		secret[0] = 0
		if len(m.secret) != n || m.secret[0] != 0x42 {
			t.Fatal("manager did not copy the secret")
		}
	}
}

func TestAccessTokenRoundTrip(t *testing.T) {
	manager, err := NewTokenManager(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := manager.IssueAccessToken(42)
	if err != nil {
		t.Fatal(err)
	}
	id, err := manager.VerifyAccessToken(raw)
	if err != nil || id != 42 {
		t.Fatalf("valid token (%d bytes): id=%d, err=%v", len(raw), id, err)
	}
}

func TestAccessTokenRejectsInvalid(t *testing.T) {
	key := bytes.Repeat([]byte{0x42}, 32)
	manager, err := NewTokenManager(key)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	validClaims := func() AccessClaims {
		return AccessClaims{TokenUse: "access", RegisteredClaims: jwt.RegisteredClaims{Issuer: "cinerec", Subject: "42", Audience: jwt.ClaimStrings{"cinerec-api"}, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(AccessTokenTTL))}}
	}
	for _, tc := range []struct {
		name   string
		change func(*AccessClaims)
		method jwt.SigningMethod
		key    []byte
	}{
		{name: "expired", change: func(c *AccessClaims) {
			c.IssuedAt = jwt.NewNumericDate(now.Add(-time.Hour))
			c.ExpiresAt = jwt.NewNumericDate(now.Add(-time.Minute))
		}},
		{name: "missing exp", change: func(c *AccessClaims) { c.ExpiresAt = nil }},
		{name: "missing iat", change: func(c *AccessClaims) { c.IssuedAt = nil }},
		{name: "future iat", change: func(c *AccessClaims) { c.IssuedAt = jwt.NewNumericDate(now.Add(time.Minute)) }},
		{name: "future nbf", change: func(c *AccessClaims) { c.NotBefore = jwt.NewNumericDate(now.Add(time.Minute)) }},
		{name: "wrong issuer", change: func(c *AccessClaims) { c.Issuer = "other" }},
		{name: "missing issuer", change: func(c *AccessClaims) { c.Issuer = "" }},
		{name: "wrong audience", change: func(c *AccessClaims) { c.Audience = jwt.ClaimStrings{"other"} }},
		{name: "missing audience", change: func(c *AccessClaims) { c.Audience = nil }},
		{name: "wrong token use", change: func(c *AccessClaims) { c.TokenUse = "refresh" }},
		{name: "missing token use", change: func(c *AccessClaims) { c.TokenUse = "" }},
		{name: "zero subject", change: func(c *AccessClaims) { c.Subject = "0" }},
		{name: "negative subject", change: func(c *AccessClaims) { c.Subject = "-42" }},
		{name: "non numeric subject", change: func(c *AccessClaims) { c.Subject = "sparrow" }},
		{name: "missing subject", change: func(c *AccessClaims) { c.Subject = "" }},
		{name: "wrong algorithm", method: jwt.SigningMethodHS384},
		{name: "wrong key", key: bytes.Repeat([]byte{0x43}, 32)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := validClaims()
			if tc.change != nil {
				tc.change(&claims)
			}
			method := tc.method
			if method == nil {
				method = jwt.SigningMethodHS256
			}
			signingKey := tc.key
			if signingKey == nil {
				signingKey = key
			}
			raw, err := jwt.NewWithClaims(method, claims).SignedString(signingKey)
			if err != nil {
				t.Fatal(err)
			}
			if id, err := manager.VerifyAccessToken(raw); err == nil || id != 0 {
				t.Fatalf("invalid token accepted: id=%d", id)
			}
		})
	}
	raw, err := manager.IssueAccessToken(42)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(raw, ".")
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Replace(payload, []byte(`"sub":"42"`), []byte(`"sub":"1"`), 1)
	if bytes.Equal(payload, changed) {
		t.Fatal("payload not modified")
	}
	parts[1] = base64.RawURLEncoding.EncodeToString(changed)
	for _, raw := range []string{"", "invalid", strings.Repeat("a", 4097), strings.Join(parts, ".")} {
		if id, err := manager.VerifyAccessToken(raw); err == nil || id != 0 {
			t.Fatal("invalid token accepted")
		}
	}
}
