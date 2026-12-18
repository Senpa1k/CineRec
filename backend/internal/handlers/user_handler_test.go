package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"app/internal/httpx"
	"app/internal/models"
)

type fakeUserService struct {
	Movies
	result          models.User
	err             error
	email, password string
	calls           int
}

func (f *fakeUserService) Register(_ context.Context, email, password string) (models.User, error) {
	f.calls++
	f.email = email
	f.password = password
	return f.result, f.err
}
func (f *fakeUserService) Login(_ context.Context, email, password string) (models.LoginResult, error) {
	f.calls++
	f.email = email
	f.password = password
	if f.err != nil {
		return models.LoginResult{}, f.err
	}
	return models.LoginResult{User: f.result, AccessToken: "test-access-token", RefreshToken: "test-refresh-token", ExpiresIn: 900}, nil
}
func TestUserHandlerContracts(t *testing.T) {
	const body = `{"email":"sparrow@forest.test","password":"forest-example-password"}`
	for _, tc := range []struct {
		name    string
		login   bool
		body    string
		err     error
		status  int
		message string
		calls   int
	}{
		{"register", false, body, nil, 201, "", 1}, {"login", true, body, nil, 200, "", 1},
		{"invalid email", false, body, models.ErrInvalidEmail, 422, "invalid email", 1},
		{"invalid password", false, body, models.ErrInvalidPassword, 422, "invalid password", 1},
		{"duplicate", false, body, models.ErrUserAlreadyExists, 409, "user already exists", 1},
		{"bad credentials", true, body, models.ErrInvalidCredentials, 401, "invalid credentials", 1},
		{"register technical error", false, body, errors.New("private database details"), 500, "internal server error", 1},
		{"login technical error", true, body, errors.New("private database details"), 500, "internal server error", 1},
		{"bad register JSON", false, "{", nil, 400, "invalid request body", 0},
		{"bad login JSON", true, "{", nil, 400, "invalid request body", 0},
		{"unknown field", true, `{"email":"a","password":"b","admin":true}`, nil, 400, "invalid request body", 0},
		{"oversize login", true, `{"password":"` + strings.Repeat("a", httpx.MB) + `"}`, nil, 413, "request body too large", 0},
		{"oversize", false, `{"password":"` + strings.Repeat("a", httpx.MB) + `"}`, nil, 413, "request body too large", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeUserService{result: models.User{ID: 1, Email: "sparrow@forest.test", PasswordHash: "private-hash-marker", CreatedAt: time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)}}
			if tc.err != nil {
				svc.err = fmt.Errorf("service: %w", tc.err)
			}
			h := NewServer(svc)
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			res := httptest.NewRecorder()
			if tc.login {
				h.Login(res, req)
			} else {
				h.Register(res, req)
			}
			if res.Code != tc.status {
				t.Fatalf("status %d, want %d", res.Code, tc.status)
			}
			if svc.calls != tc.calls {
				t.Fatalf("service calls %d, want %d", svc.calls, tc.calls)
			}
			if tc.calls == 1 && (svc.email != "sparrow@forest.test" || svc.password != "forest-example-password") {
				t.Fatal("wrong request mapping")
			}
			if strings.Contains(res.Body.String(), "private-hash-marker") || strings.Contains(res.Body.String(), "private database details") || strings.Contains(res.Body.String(), "forest-example-password") {
				t.Fatal("private data in HTTP response")
			}
			if res.Header().Get("Content-Type") != "application/json" {
				t.Fatal("expected JSON content type")
			}
			if tc.status < 300 {
				var got map[string]any
				if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if tc.login {
					if len(got) != 5 || got["accessToken"] != "test-access-token" || got["refreshToken"] != "test-refresh-token" || got["tokenType"] != "Bearer" || got["expiresIn"] != float64(900) {
						t.Fatal("invalid login response contract")
					}
					if res.Header().Get("Cache-Control") != "no-store" {
						t.Fatal("token response must not be cached")
					}
					user, ok := got["user"].(map[string]any)
					if !ok {
						t.Fatal("missing user object")
					}
					got = user
				} else if res.Header().Get("Cache-Control") == "no-store" {
					t.Fatal("registration cache contract unexpectedly changed")
				}
				if len(got) != 3 || got["id"] != float64(1) || got["email"] != "sparrow@forest.test" || got["createdAt"] != "2026-12-14T10:00:00Z" {
					t.Fatalf("unexpected public response: %s", res.Body.String())
				}
			} else if tc.message != "" {
				if strings.Contains(res.Body.String(), "test-access-token") || strings.Contains(res.Body.String(), "test-refresh-token") || strings.Contains(res.Body.String(), `"accessToken"`) || strings.Contains(res.Body.String(), `"refreshToken"`) {
					t.Fatal("token returned on failure")
				}
				var got map[string]string
				if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || got["message"] != tc.message {
					t.Fatalf("unexpected error response: %s", res.Body.String())
				}
			}
		})
	}
}
