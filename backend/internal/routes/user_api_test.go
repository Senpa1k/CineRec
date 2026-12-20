package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"app/internal/handlers"
	"app/internal/models"
)

type authRouteServiceStub struct {
	handlers.Movies
	registered, authenticated int
	lookedUpUserID            int
	lookupCalls               int
	logoutCalls               int
	logoutAllCalls            int
	logoutToken               string
	logoutAllUserID           int
}

func (s *authRouteServiceStub) Register(_ context.Context, email, password string) (models.User, error) {
	s.registered++
	return models.User{ID: 1, Email: email}, nil
}

func (s *authRouteServiceStub) GetByID(_ context.Context, id int) (models.User, error) {
	s.lookupCalls++
	s.lookedUpUserID = id
	return models.User{ID: id, Email: "sparrow@forest.test"}, nil
}

func (s *authRouteServiceStub) Login(_ context.Context, email, password string) (models.LoginResult, error) {
	s.authenticated++
	return models.LoginResult{User: models.User{ID: 1, Email: email}, AccessToken: "test-access-token", RefreshToken: "test-refresh-token", ExpiresIn: 900}, nil
}

func TestMeRouteRequiresAccessTokenAndReturnsCurrentUser(t *testing.T) {
	svc := &authRouteServiceStub{}
	handler, accessToken := newTestAPIHandler(t, svc)

	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/api/users/me", nil))
	if unauthorized.Code != http.StatusUnauthorized || svc.lookupCalls != 0 {
		t.Fatalf("without access token: status=%d service calls=%d, want 401/0", unauthorized.Code, svc.lookupCalls)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/users/me", nil)
	request.Header.Set("Authorization", "Bearer "+accessToken)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", response.Code, response.Body.String())
	}
	if got, want := strings.TrimSpace(response.Body.String()), `{"id":42,"email":"sparrow@forest.test"}`; got != want {
		t.Fatalf("body=%s, want %s", got, want)
	}
	if svc.lookupCalls != 1 || svc.lookedUpUserID != 42 {
		t.Fatalf("service lookup calls/user ID = %d/%d, want 1/42", svc.lookupCalls, svc.lookedUpUserID)
	}
}

func (s *authRouteServiceStub) Refresh(_ context.Context, _ string) (models.LoginResult, error) {
	return models.LoginResult{AccessToken: "new-access-token", RefreshToken: "new-refresh-token", ExpiresIn: 900}, nil
}

func (s *authRouteServiceStub) Logout(_ context.Context, refreshToken string) error {
	s.logoutCalls++
	s.logoutToken = refreshToken
	return nil
}

func (s *authRouteServiceStub) LogoutAll(_ context.Context, userID int) error {
	s.logoutAllCalls++
	s.logoutAllUserID = userID
	return nil
}

func TestLogoutRoutesAuthPolicy(t *testing.T) {
	svc := &authRouteServiceStub{}
	handler, accessToken := newTestAPIHandler(t, svc)

	logoutRequest := httptest.NewRequest(http.MethodPost, "/api/auth/logout", strings.NewReader(`{"refresh_token":"session-refresh-token"}`))
	logoutResponse := httptest.NewRecorder()
	handler.ServeHTTP(logoutResponse, logoutRequest)
	if logoutResponse.Code != http.StatusNoContent || logoutResponse.Body.Len() != 0 {
		t.Fatalf("logout response = %d %q, want empty 204", logoutResponse.Code, logoutResponse.Body.String())
	}
	if svc.logoutCalls != 1 || svc.logoutToken != "session-refresh-token" {
		t.Fatalf("logout calls/token = %d/%q, want 1/session-refresh-token", svc.logoutCalls, svc.logoutToken)
	}

	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodPost, "/api/auth/logout-all", nil))
	if unauthorized.Code != http.StatusUnauthorized || svc.logoutAllCalls != 0 {
		t.Fatalf("logout-all without access token = %d calls=%d, want 401/0", unauthorized.Code, svc.logoutAllCalls)
	}

	logoutAllRequest := httptest.NewRequest(http.MethodPost, "/api/auth/logout-all", nil)
	logoutAllRequest.Header.Set("Authorization", "Bearer "+accessToken)
	logoutAllResponse := httptest.NewRecorder()
	handler.ServeHTTP(logoutAllResponse, logoutAllRequest)
	if logoutAllResponse.Code != http.StatusNoContent || logoutAllResponse.Body.Len() != 0 {
		t.Fatalf("logout-all response = %d %q, want empty 204", logoutAllResponse.Code, logoutAllResponse.Body.String())
	}
	if svc.logoutAllCalls != 1 || svc.logoutAllUserID != 42 {
		t.Fatalf("logout-all calls/user ID = %d/%d, want 1/42", svc.logoutAllCalls, svc.logoutAllUserID)
	}
}

func TestAuthRoutes(t *testing.T) {
	for _, tc := range []struct {
		path                              string
		status, registered, authenticated int
	}{
		{"/api/auth/register", http.StatusCreated, 1, 0},
		{"/api/auth/login", http.StatusOK, 0, 1},
		{"/api/register", http.StatusMethodNotAllowed, 0, 0},
		{"/api/login", http.StatusMethodNotAllowed, 0, 0},
	} {
		t.Run(tc.path, func(t *testing.T) {
			svc := &authRouteServiceStub{}
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(`{"email":"sparrow@forest.test","password":"forest-example-password"}`))
			res := httptest.NewRecorder()
			handler, _ := newTestAPIHandler(t, svc)
			handler.ServeHTTP(res, req)
			if res.Code != tc.status || svc.registered != tc.registered || svc.authenticated != tc.authenticated {
				t.Fatalf("status=%d register=%d authenticate=%d; want %d/%d/%d", res.Code, svc.registered, svc.authenticated, tc.status, tc.registered, tc.authenticated)
			}
		})
	}
}
