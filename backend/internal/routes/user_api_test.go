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
}

func (s *authRouteServiceStub) Register(_ context.Context, email, password string) (models.User, error) {
	s.registered++
	return models.User{ID: 1, Email: email}, nil
}

func (s *authRouteServiceStub) Login(_ context.Context, email, password string) (models.LoginResult, error) {
	s.authenticated++
	return models.LoginResult{User: models.User{ID: 1, Email: email}, AccessToken: "test-access-token", RefreshToken: "test-refresh-token", ExpiresIn: 900}, nil
}

func (s *authRouteServiceStub) Refresh(_ context.Context, _ string) (models.LoginResult, error) {
	return models.LoginResult{AccessToken: "new-access-token", RefreshToken: "new-refresh-token", ExpiresIn: 900}, nil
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
			NewAPIHandler(svc).ServeHTTP(res, req)
			if res.Code != tc.status || svc.registered != tc.registered || svc.authenticated != tc.authenticated {
				t.Fatalf("status=%d register=%d authenticate=%d; want %d/%d/%d", res.Code, svc.registered, svc.authenticated, tc.status, tc.registered, tc.authenticated)
			}
		})
	}
}
