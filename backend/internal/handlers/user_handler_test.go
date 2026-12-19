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

	"app/internal/authctx"
	"app/internal/httpx"
	"app/internal/models"
)

type fakeUserService struct {
	Movies
	result          models.User
	getByIDResult   models.User
	refreshResult   models.LoginResult
	err             error
	email, password string
	refreshToken    string
	userID          int
	getByIDCalls    int
	logoutCalls     int
	logoutAllCalls  int
	logoutUserID    int
	calls           int
}

func (f *fakeUserService) Register(_ context.Context, email, password string) (models.User, error) {
	f.calls++
	f.email = email
	f.password = password
	return f.result, f.err
}

func (f *fakeUserService) GetByID(_ context.Context, userID int) (models.User, error) {
	f.getByIDCalls++
	f.userID = userID
	return f.getByIDResult, f.err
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

func (f *fakeUserService) Refresh(_ context.Context, refreshToken string) (models.LoginResult, error) {
	f.calls++
	f.refreshToken = refreshToken
	if f.err != nil {
		return models.LoginResult{}, f.err
	}
	if f.refreshResult.AccessToken != "" || f.refreshResult.RefreshToken != "" {
		return f.refreshResult, nil
	}
	return models.LoginResult{AccessToken: "new-access-token", RefreshToken: "new-refresh-token", ExpiresIn: 900}, nil
}

func (f *fakeUserService) Logout(_ context.Context, refreshToken string) error {
	f.logoutCalls++
	f.refreshToken = refreshToken
	return f.err
}

func (f *fakeUserService) LogoutAll(_ context.Context, userID int) error {
	f.logoutAllCalls++
	f.logoutUserID = userID
	return f.err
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
					if len(got) != 5 || got["access_token"] != "test-access-token" || got["refresh_token"] != "test-refresh-token" || got["token_type"] != "Bearer" || got["expires_in"] != float64(900) {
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
				if len(got) != 3 || got["id"] != float64(1) || got["email"] != "sparrow@forest.test" || got["created_at"] != "2026-12-14T10:00:00Z" {
					t.Fatalf("unexpected public response: %s", res.Body.String())
				}
			} else if tc.message != "" {
				if strings.Contains(res.Body.String(), "test-access-token") || strings.Contains(res.Body.String(), "test-refresh-token") || strings.Contains(res.Body.String(), `"access_token"`) || strings.Contains(res.Body.String(), `"refresh_token"`) {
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

func TestRefreshHandlerContracts(t *testing.T) {
	const validToken = "valid-refresh-token"
	dbErr := errors.New("postgres-private-error-marker")
	for _, tc := range []struct {
		name        string
		body        string
		serviceErr  error
		status      int
		message     string
		wantCalls   int
		wantToken   string
		wantSuccess bool
	}{
		{name: "success", body: `{"refresh_token":"` + validToken + `"}`, status: http.StatusOK, wantCalls: 1, wantToken: validToken, wantSuccess: true},
		{name: "empty body", body: "", status: http.StatusBadRequest, message: "invalid request body"},
		{name: "malformed JSON", body: "{", status: http.StatusBadRequest, message: "invalid request body"},
		{name: "missing refresh token", body: `{}`, status: http.StatusBadRequest, message: "refresh token empty"},
		{name: "empty refresh token", body: `{"refresh_token":""}`, status: http.StatusBadRequest, message: "refresh token empty"},
		{name: "invalid token", body: `{"refresh_token":"` + validToken + `"}`, serviceErr: models.ErrInvalidRefreshToken, status: http.StatusUnauthorized, message: "invalid refresh token", wantCalls: 1, wantToken: validToken},
		{name: "expired session", body: `{"refresh_token":"` + validToken + `"}`, serviceErr: models.ErrInvalidRefreshToken, status: http.StatusUnauthorized, message: "invalid refresh token", wantCalls: 1, wantToken: validToken},
		{name: "revoked session", body: `{"refresh_token":"` + validToken + `"}`, serviceErr: models.ErrInvalidRefreshToken, status: http.StatusUnauthorized, message: "invalid refresh token", wantCalls: 1, wantToken: validToken},
		{name: "reused old token", body: `{"refresh_token":"` + validToken + `"}`, serviceErr: models.ErrInvalidRefreshToken, status: http.StatusUnauthorized, message: "invalid refresh token", wantCalls: 1, wantToken: validToken},
		{name: "storage unavailable", body: `{"refresh_token":"` + validToken + `"}`, serviceErr: fmt.Errorf("refresh repository: %w", dbErr), status: http.StatusInternalServerError, message: "internal server error", wantCalls: 1, wantToken: validToken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeUserService{err: tc.serviceErr}
			h := NewServer(svc)
			req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(tc.body))
			res := httptest.NewRecorder()
			h.Refresh(res, req)

			if res.Code != tc.status {
				t.Fatalf("status = %d, want %d; body=%s", res.Code, tc.status, res.Body.String())
			}
			if svc.calls != tc.wantCalls || svc.refreshToken != tc.wantToken {
				t.Fatalf("refresh calls/token = %d/%q, want %d/%q", svc.calls, svc.refreshToken, tc.wantCalls, tc.wantToken)
			}
			if res.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", res.Header().Get("Cache-Control"))
			}
			if tc.wantSuccess {
				var got map[string]any
				if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if len(got) != 4 || got["access_token"] != "new-access-token" || got["refresh_token"] != "new-refresh-token" || got["token_type"] != "Bearer" || got["expires_in"] != float64(900) {
					t.Fatalf("unexpected refresh response: %s", res.Body.String())
				}
				return
			}
			if strings.Contains(res.Body.String(), validToken) || strings.Contains(res.Body.String(), "new-access-token") || strings.Contains(res.Body.String(), "new-refresh-token") || strings.Contains(res.Body.String(), dbErr.Error()) {
				t.Fatal("error response leaked a refresh token, access token, or internal storage error")
			}

			var got map[string]string
			if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || got["message"] != tc.message {
				t.Fatalf("unexpected error response: %s", res.Body.String())
			}
		})
	}
}

func TestMeHandler(t *testing.T) {
	storeErr := errors.New("private database details")
	for _, tc := range []struct {
		name       string
		contextID  int
		serviceErr error
		status     int
		body       string
		wantCalls  int
	}{
		{name: "success", contextID: 42, status: http.StatusOK, body: `{"id":42,"email":"sparrow@forest.test"}`, wantCalls: 1},
		{name: "missing user ID in context", status: http.StatusUnauthorized, body: `{"message":"unauthorized"}`},
		{name: "user no longer exists", contextID: 42, serviceErr: models.ErrUserNotFound, status: http.StatusNotFound, body: `{"message":"user not found"}`, wantCalls: 1},
		{name: "storage failure", contextID: 42, serviceErr: storeErr, status: http.StatusInternalServerError, body: `{"message":"internal server error"}`, wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeUserService{
				getByIDResult: models.User{ID: 42, Email: "sparrow@forest.test", PasswordHash: "private-hash-marker"},
				err:           tc.serviceErr,
			}
			h := NewServer(svc)
			req := httptest.NewRequest(http.MethodGet, "/api/users/me", nil)
			if tc.contextID != 0 {
				ctx, err := authctx.WithUserID(req.Context(), tc.contextID)
				if err != nil {
					t.Fatal(err)
				}
				req = req.WithContext(ctx)
			}
			res := httptest.NewRecorder()
			h.Me(res, req)

			if res.Code != tc.status || strings.TrimSpace(res.Body.String()) != tc.body {
				t.Fatalf("response = %d %s, want %d %s", res.Code, res.Body.String(), tc.status, tc.body)
			}
			if svc.getByIDCalls != tc.wantCalls || (tc.wantCalls == 1 && svc.userID != tc.contextID) {
				t.Fatalf("service calls/user ID = %d/%d, want %d/%d", svc.getByIDCalls, svc.userID, tc.wantCalls, tc.contextID)
			}
			if strings.Contains(res.Body.String(), "private-hash-marker") || strings.Contains(res.Body.String(), storeErr.Error()) {
				t.Fatal("response leaked the password hash or internal database error")
			}
			if res.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", res.Header().Get("Content-Type"))
			}
		})
	}
}

func TestLogoutHandlerContracts(t *testing.T) {
	const validToken = "opaque-refresh-token"
	dbErr := errors.New("postgres-private-error-marker")
	for _, tc := range []struct {
		name       string
		body       string
		serviceErr error
		status     int
		message    string
		wantCalls  int
	}{
		{name: "success", body: `{"refresh_token":"` + validToken + `"}`, status: http.StatusNoContent, wantCalls: 1},
		{name: "empty body", body: "", status: http.StatusBadRequest, message: "invalid request body"},
		{name: "malformed JSON", body: "{", status: http.StatusBadRequest, message: "invalid request body"},
		{name: "missing refresh token", body: `{}`, status: http.StatusBadRequest, message: "refresh token empty"},
		{name: "invalid refresh token", body: `{"refresh_token":"` + validToken + `"}`, serviceErr: models.ErrInvalidRefreshToken, status: http.StatusUnauthorized, message: "invalid refresh token", wantCalls: 1},
		{name: "storage failure", body: `{"refresh_token":"` + validToken + `"}`, serviceErr: fmt.Errorf("revoke session: %w", dbErr), status: http.StatusInternalServerError, message: "internal server error", wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeUserService{err: tc.serviceErr}
			h := NewServer(svc)
			req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", strings.NewReader(tc.body))
			res := httptest.NewRecorder()
			h.Logout(res, req)

			if res.Code != tc.status || svc.logoutCalls != tc.wantCalls {
				t.Fatalf("status/calls = %d/%d, want %d/%d; body=%s", res.Code, svc.logoutCalls, tc.status, tc.wantCalls, res.Body.String())
			}
			if tc.status == http.StatusNoContent {
				if res.Body.Len() != 0 {
					t.Fatalf("204 response body is not empty: %q", res.Body.String())
				}
				if svc.refreshToken != validToken {
					t.Fatalf("refresh token = %q, want %q", svc.refreshToken, validToken)
				}
				return
			}
			if strings.Contains(res.Body.String(), validToken) || strings.Contains(res.Body.String(), dbErr.Error()) {
				t.Fatal("error response leaked refresh token or PostgreSQL error")
			}
			var got map[string]string
			if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || got["message"] != tc.message {
				t.Fatalf("unexpected error response: %s", res.Body.String())
			}
		})
	}
}

func TestLogoutAllHandlerContracts(t *testing.T) {
	dbErr := errors.New("postgres-private-error-marker")
	for _, tc := range []struct {
		name       string
		contextID  int
		serviceErr error
		status     int
		message    string
		wantCalls  int
	}{
		{name: "success", contextID: 42, status: http.StatusNoContent, wantCalls: 1},
		{name: "missing authenticated user", status: http.StatusUnauthorized, message: "unauthorized"},
		{name: "storage failure", contextID: 42, serviceErr: dbErr, status: http.StatusInternalServerError, message: "internal server error", wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeUserService{err: tc.serviceErr}
			h := NewServer(svc)
			req := httptest.NewRequest(http.MethodPost, "/api/auth/logout-all", nil)
			if tc.contextID > 0 {
				ctx, err := authctx.WithUserID(req.Context(), tc.contextID)
				if err != nil {
					t.Fatal(err)
				}
				req = req.WithContext(ctx)
			}
			res := httptest.NewRecorder()
			h.LogoutAll(res, req)

			if res.Code != tc.status || svc.logoutAllCalls != tc.wantCalls {
				t.Fatalf("status/calls = %d/%d, want %d/%d; body=%s", res.Code, svc.logoutAllCalls, tc.status, tc.wantCalls, res.Body.String())
			}
			if tc.status == http.StatusNoContent {
				if res.Body.Len() != 0 {
					t.Fatalf("204 response body is not empty: %q", res.Body.String())
				}
				if svc.logoutUserID != tc.contextID {
					t.Fatalf("user ID = %d, want %d", svc.logoutUserID, tc.contextID)
				}
				return
			}
			if strings.Contains(res.Body.String(), dbErr.Error()) {
				t.Fatal("error response leaked PostgreSQL error")
			}
			var got map[string]string
			if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || got["message"] != tc.message {
				t.Fatalf("unexpected error response: %s", res.Body.String())
			}
		})
	}
}
