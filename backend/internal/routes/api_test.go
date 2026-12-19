package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"app/internal/handlers"
	"app/internal/httpx"
	"app/internal/models"
	"app/internal/security"
	"app/internal/services"
)

// Compose only the movie service for movie-only tests.
type movieOnlyServices struct {
	*services.MovieService
	handlers.User
}

// A scripted test double, not a production storage implementation.
type routeRepositoryStub struct {
	list      []models.Movie
	created   models.Movie
	listCalls int
}

func (r *routeRepositoryStub) List(ctx context.Context, filters models.MovieFilter) ([]models.Movie, error) {
	r.listCalls++
	return r.list, nil
}
func (r *routeRepositoryStub) Create(ctx context.Context, movie models.Movie) (models.Movie, error) {
	if movie.Title == "Toy Story" {
		return models.Movie{}, models.ErrMovieAlreadyExists
	}
	movie.ID = 3
	r.created = movie
	return movie, nil
}
func (r *routeRepositoryStub) FindByID(ctx context.Context, id int) (models.Movie, error) {
	if r.created.ID != 0 && r.created.ID == id {
		return r.created, nil
	}
	return models.Movie{}, models.ErrMovieNotFound
}

func newTestAPIHandler(t *testing.T, svc handlers.Services) (http.Handler, string) {
	t.Helper()
	manager, err := security.NewTokenManager(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	token, err := manager.IssueAccessToken(42)
	if err != nil {
		t.Fatal(err)
	}
	return NewAPIHandler(svc, manager), token
}

func TestMoviesHTTPAPI(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantBody   string
	}{
		{name: "list seeded movies", method: http.MethodGet, path: "/api/movies", wantStatus: http.StatusOK, wantBody: `[{"id":1,"title":"Toy Story","year":1995},{"id":2,"title":"Jumanji","year":1995}]`},
		{name: "filter movies", method: http.MethodGet, path: "/api/movies?year=1995&q=toy&limit=1", wantStatus: http.StatusOK, wantBody: `[{"id":1,"title":"Toy Story","year":1995}]`},
		{name: "reject invalid filter", method: http.MethodGet, path: "/api/movies?year=abc", wantStatus: http.StatusBadRequest},
		{name: "reject repeated filter", method: http.MethodGet, path: "/api/movies?year=1995&year=2000", wantStatus: http.StatusBadRequest},
		{name: "reject zero year", method: http.MethodGet, path: "/api/movies?year=0", wantStatus: http.StatusBadRequest},
		{name: "reject negative limit", method: http.MethodGet, path: "/api/movies?limit=-1", wantStatus: http.StatusBadRequest},
		{name: "reject zero limit", method: http.MethodGet, path: "/api/movies?limit=0", wantStatus: http.StatusBadRequest},
		{name: "reject empty year", method: http.MethodGet, path: "/api/movies?year=", wantStatus: http.StatusBadRequest},
		{name: "reject repeated limit", method: http.MethodGet, path: "/api/movies?limit=1&limit=2", wantStatus: http.StatusBadRequest},
		{name: "large limit", method: http.MethodGet, path: "/api/movies?limit=101", wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid limit"}`},
		{name: "zero page", method: http.MethodGet, path: "/api/movies?page=0", wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid page"}`},
		{name: "negative page", method: http.MethodGet, path: "/api/movies?page=-1", wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid page"}`},
		{name: "large page", method: http.MethodGet, path: "/api/movies?page=1000001", wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid page"}`},
		{name: "repeated page", method: http.MethodGet, path: "/api/movies?page=1&page=2", wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid page"}`},
		{name: "invalid sort", method: http.MethodGet, path: "/api/movies?sort=unknown", wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid sort"}`},
		{name: "empty sort", method: http.MethodGet, path: "/api/movies?sort=", wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid sort"}`},
		{name: "invalid order", method: http.MethodGet, path: "/api/movies?order=random", wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid order"}`},
		{name: "empty order", method: http.MethodGet, path: "/api/movies?order=", wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid order"}`},
		{name: "invalid min year", method: http.MethodGet, path: "/api/movies?min_year=1500", wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid min_year"}`},
		{name: "invalid max year", method: http.MethodGet, path: "/api/movies?max_year=2101", wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid max_year"}`},
		{name: "zero min year", method: http.MethodGet, path: "/api/movies?min_year=0", wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid min_year"}`},
		{name: "reversed range", method: http.MethodGet, path: "/api/movies?min_year=2020&max_year=2000", wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid year range"}`},
		{name: "repeated q", method: http.MethodGet, path: "/api/movies?q=a&q=b", wantStatus: http.StatusBadRequest, wantBody: `{"message":"invalid q"}`},
		{name: "limit movies", method: http.MethodGet, path: "/api/movies?limit=1", wantStatus: http.StatusOK, wantBody: `[{"id":1,"title":"Toy Story","year":1995}]`},
		{name: "no matching movies", method: http.MethodGet, path: "/api/movies?year=2000", wantStatus: http.StatusOK, wantBody: `[]`},
		{name: "unknown movie", method: http.MethodGet, path: "/api/movies/999", wantStatus: http.StatusNotFound, wantBody: `{"message":"Movie not found"}`},
		{name: "invalid movie id", method: http.MethodGet, path: "/api/movies/nope", wantStatus: http.StatusBadRequest, wantBody: `{"message":"Invalid ID"}`},
		{name: "create movie", method: http.MethodPost, path: "/api/movies", body: `{"title":"Interstellar","year":2014}`, wantStatus: http.StatusCreated, wantBody: `{"id":3,"title":"Interstellar","year":2014}`},
		{name: "create movie requires access token", method: http.MethodPost, path: "/api/movies", body: `{"title":"Interstellar","year":2014}`, wantStatus: http.StatusUnauthorized, wantBody: `{"message":"unauthorized"}`},
		{name: "reject invalid movie", method: http.MethodPost, path: "/api/movies", body: `{"title":"","year":2014}`, wantStatus: http.StatusUnprocessableEntity},
		{name: "reject invalid JSON", method: http.MethodPost, path: "/api/movies", body: `{`, wantStatus: http.StatusBadRequest},
		{name: "reject duplicate movie", method: http.MethodPost, path: "/api/movies", body: `{"title":"Toy Story","year":1995}`, wantStatus: http.StatusConflict, wantBody: `{"message":"movie already exists"}`},
		{name: "reject oversized JSON", method: http.MethodPost, path: "/api/movies", body: `{"title":"` + strings.Repeat("a", httpx.MB) + `","year":2014}`, wantStatus: http.StatusRequestEntityTooLarge, wantBody: `{"message":"request body too large"}`},
		{name: "reject oversized trailing whitespace", method: http.MethodPost, path: "/api/movies", body: `{"title":"Interstellar","year":2014}` + strings.Repeat(" ", httpx.MB), wantStatus: http.StatusRequestEntityTooLarge, wantBody: `{"message":"request body too large"}`},
		{name: "api version endpoint", method: http.MethodGet, path: "/api/version", wantStatus: http.StatusOK, wantBody: `{"version":"0.1.0"}`},
		{name: "about endpoint", method: http.MethodGet, path: "/api/about", wantStatus: http.StatusOK, wantBody: `{"name":"CineRec","version":"0.1.0","developer":"Hedgehog","tester":"Sparrow"}`},
		{name: "native about endpoint", method: http.MethodGet, path: "/api/about_native", wantStatus: http.StatusOK, wantBody: `{"name":"CineRec","version":"0.1.0","developer":"Hedgehog","tester":"Sparrow"}`},
		{name: "unknown API endpoint", method: http.MethodGet, path: "/api/unknown", wantStatus: http.StatusNotFound, wantBody: `{"message":"Not found"}`},
		{name: "method not allowed", method: http.MethodDelete, path: "/api/movies", wantStatus: http.StatusMethodNotAllowed},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &routeRepositoryStub{}
			switch tc.name {
			case "list seeded movies":
				repo.list = []models.Movie{{ID: 1, Title: "Toy Story", Year: 1995}, {ID: 2, Title: "Jumanji", Year: 1995}}
			case "filter movies", "limit movies":
				repo.list = []models.Movie{{ID: 1, Title: "Toy Story", Year: 1995}}
			}
			handler, accessToken := newTestAPIHandler(t, movieOnlyServices{MovieService: services.NewMovieService(repo)})
			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.method == http.MethodPost && tc.wantStatus != http.StatusUnauthorized {
				request.Header.Set("Authorization", "Bearer "+accessToken)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body: %s", response.Code, tc.wantStatus, response.Body.String())
			}
			if tc.method == http.MethodGet && strings.HasPrefix(tc.path, "/api/movies?") && tc.wantStatus == http.StatusBadRequest && repo.listCalls != 0 {
				t.Fatal("invalid filter reached repository")
			}
			if tc.wantBody != "" && strings.TrimSpace(response.Body.String()) != tc.wantBody {
				t.Fatalf("body = %s, want %s", response.Body.String(), tc.wantBody)
			}
			if strings.HasPrefix(tc.path, "/api/") && tc.wantStatus < 500 && !strings.HasPrefix(tc.path, "/api/movies") && tc.path != "/api/version" {
				var body map[string]any
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
					t.Fatalf("response is not JSON: %v", err)
				}
			}
		})
	}
}

func TestCreatedMovieCanBeRead(t *testing.T) {
	handler, accessToken := newTestAPIHandler(t, movieOnlyServices{MovieService: services.NewMovieService(&routeRepositoryStub{})})
	request := httptest.NewRequest(http.MethodPost, "/api/movies", strings.NewReader(`{"title":"Interstellar","year":2014}`))
	request.Header.Set("Authorization", "Bearer "+accessToken)
	created := httptest.NewRecorder()
	handler.ServeHTTP(created, request)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d", created.Code, http.StatusCreated)
	}

	request = httptest.NewRequest(http.MethodGet, "/api/movies/3", nil)
	read := httptest.NewRecorder()
	handler.ServeHTTP(read, request)
	if read.Code != http.StatusOK {
		t.Fatalf("read status = %d, want %d", read.Code, http.StatusOK)
	}
	if got, want := strings.TrimSpace(read.Body.String()), `{"id":3,"title":"Interstellar","year":2014}`; got != want {
		t.Fatalf("read body = %s, want %s", got, want)
	}
}
