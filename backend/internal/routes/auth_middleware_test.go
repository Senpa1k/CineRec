package routes

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"app/internal/authctx"
	"app/internal/security"

	"github.com/golang-jwt/jwt/v5"
)

type accessTokenVerifierStub struct {
	userID int
	err    error
	seen   string
	calls  int
}

func (s *accessTokenVerifierStub) VerifyAccessToken(rawToken string) (int, error) {
	s.calls++
	s.seen = rawToken
	return s.userID, s.err
}

func TestRequireAccessToken(t *testing.T) {
	verifyErr := errors.New("private verification error")
	for _, tc := range []struct {
		name          string
		authorization []string
		verifierID    int
		verifierErr   error
		wantStatus    int
		wantCalls     int
		wantToken     string
		wantUserID    int
	}{
		{name: "missing header", wantStatus: http.StatusUnauthorized},
		{name: "wrong scheme", authorization: []string{"Basic abc"}, wantStatus: http.StatusUnauthorized},
		{name: "empty token", authorization: []string{"Bearer "}, wantStatus: http.StatusUnauthorized},
		{name: "extra authorization fields", authorization: []string{"Bearer abc extra"}, wantStatus: http.StatusUnauthorized},
		{name: "multiple authorization headers", authorization: []string{"Bearer one", "Bearer two"}, wantStatus: http.StatusUnauthorized},
		{name: "invalid token", authorization: []string{"Bearer invalid"}, verifierErr: verifyErr, wantStatus: http.StatusUnauthorized, wantCalls: 1, wantToken: "invalid"},
		{name: "verified token with invalid user ID", authorization: []string{"Bearer valid"}, wantStatus: http.StatusUnauthorized, wantCalls: 1, wantToken: "valid"},
		{name: "valid token", authorization: []string{"bearer valid-token"}, verifierID: 42, wantStatus: http.StatusNoContent, wantCalls: 1, wantToken: "valid-token", wantUserID: 42},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verifier := &accessTokenVerifierStub{userID: tc.verifierID, err: tc.verifierErr}
			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				if userID, ok := authctx.UserIDFromContext(r.Context()); !ok || userID != tc.wantUserID {
					t.Errorf("context user ID = %d, %t; want %d, true", userID, ok, tc.wantUserID)
				}
				w.WriteHeader(http.StatusNoContent)
			})
			request := httptest.NewRequest(http.MethodGet, "/protected", nil)
			request.Header[http.CanonicalHeaderKey("Authorization")] = tc.authorization
			response := httptest.NewRecorder()

			requireAccessToken(verifier)(next).ServeHTTP(response, request)

			if response.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, tc.wantStatus, response.Body.String())
			}
			if verifier.calls != tc.wantCalls || verifier.seen != tc.wantToken {
				t.Fatalf("verifier calls/token = %d/%q, want %d/%q", verifier.calls, verifier.seen, tc.wantCalls, tc.wantToken)
			}
			if called != (tc.wantStatus == http.StatusNoContent) {
				t.Fatalf("next handler called = %t, want %t", called, tc.wantStatus == http.StatusNoContent)
			}
			if tc.wantStatus == http.StatusUnauthorized {
				if response.Header().Get("WWW-Authenticate") != "Bearer" {
					t.Errorf("WWW-Authenticate = %q, want Bearer", response.Header().Get("WWW-Authenticate"))
				}
				if strings.Contains(response.Body.String(), verifyErr.Error()) {
					t.Error("verification details leaked into response")
				}
			}
		})
	}
}

func TestRequireAccessTokenRejectsInvalidJWTs(t *testing.T) {
	secret := make([]byte, 32)
	manager, err := security.NewTokenManager(secret)
	if err != nil {
		t.Fatal(err)
	}
	validToken, err := manager.IssueAccessToken(42)
	if err != nil {
		t.Fatal(err)
	}

	otherSecret := make([]byte, 32)
	otherSecret[0] = 1
	otherManager, err := security.NewTokenManager(otherSecret)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	expiredToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, security.AccessClaims{
		TokenUse: "access",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "cinerec",
			Subject:   "42",
			Audience:  jwt.ClaimStrings{"cinerec-api"},
			IssuedAt:  jwt.NewNumericDate(now.Add(-2 * time.Hour)),
			ExpiresAt: jwt.NewNumericDate(now.Add(-time.Hour)),
		},
	}).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name     string
		verifier AccessTokenVerifier
		token    string
	}{
		{name: "invalid signature", verifier: otherManager, token: validToken},
		{name: "expired token", verifier: manager, token: expiredToken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })
			request := httptest.NewRequest(http.MethodGet, "/protected", nil)
			request.Header.Set("Authorization", "Bearer "+tc.token)
			response := httptest.NewRecorder()

			requireAccessToken(tc.verifier)(next).ServeHTTP(response, request)

			if response.Code != http.StatusUnauthorized || called {
				t.Fatalf("status=%d next called=%t, want 401/false", response.Code, called)
			}
		})
	}
}

func TestRequireAccessTokenPreservesRequestContext(t *testing.T) {
	type requestKey struct{}
	parent := context.WithValue(context.Background(), requestKey{}, "request-value")
	verifier := &accessTokenVerifierStub{userID: 7}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Context().Value(requestKey{}); got != "request-value" {
			t.Errorf("parent context value = %v, want request-value", got)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodGet, "/protected", nil).WithContext(parent)
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()

	requireAccessToken(verifier)(next).ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", response.Code)
	}
}
