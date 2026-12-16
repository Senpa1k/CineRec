package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"app/internal/models"
)

type fakeMovieService struct {
	User // unused by movie-only tests; unexpected calls fail

	createErr error
	listErr   error
	findErr   error
}

func (f *fakeMovieService) Create(
	ctx context.Context,
	title string,
	year int,
) (models.Movie, error) {
	return models.Movie{}, f.createErr
}

func (f *fakeMovieService) ListWithFilters(
	ctx context.Context,
	filters models.MovieFilter,
) ([]models.Movie, error) {
	return nil, f.listErr
}

func (f *fakeMovieService) FindByID(
	ctx context.Context,
	id int,
) (models.Movie, error) {
	return models.Movie{}, f.findErr
}

func TestStoreInternalError(t *testing.T) {
	service := &fakeMovieService{
		createErr: errors.New("database unavailable"),
	}
	handler := NewServer(service)
	request := httptest.NewRequest(http.MethodPost, "/api/movies",
		strings.NewReader(`{"title":"Interstellar","year":2014}`))
	response := httptest.NewRecorder()

	handler.Store(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	if got, want := response.Body.String(), `{"message":"internal server error"}`; got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
}

func TestStoreWrappedDomainErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		body   string
	}{
		{"duplicate", models.ErrMovieAlreadyExists, http.StatusConflict, `{"message":"movie already exists"}`},
		{"invalid title", models.ErrInvalidTitle, http.StatusUnprocessableEntity, `{"message":"invalid title"}`},
		{"invalid year", models.ErrInvalidYear, http.StatusUnprocessableEntity, `{"message":"invalid year"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := NewServer(&fakeMovieService{createErr: fmt.Errorf("private service context: %w", tc.err)})
			request := httptest.NewRequest(http.MethodPost, "/api/movies",
				strings.NewReader(`{"title":"Interstellar","year":2014}`))
			response := httptest.NewRecorder()

			handler.Store(response, request)

			if response.Code != tc.status || response.Body.String() != tc.body {
				t.Fatalf("got %d %q, want %d %q", response.Code, response.Body.String(), tc.status, tc.body)
			}
		})
	}
}

func TestReadServiceErrors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		service fakeMovieService
		show    bool
		status  int
		body    string
	}{
		{"list unavailable", fakeMovieService{listErr: errors.New("private database error")}, false, 500, `{"message":"internal server error"}`},
		{"find unavailable", fakeMovieService{findErr: errors.New("private database error")}, true, 500, `{"message":"internal server error"}`},
		{"wrapped not found", fakeMovieService{findErr: fmt.Errorf("private: %w", models.ErrMovieNotFound)}, true, 404, `{"message":"Movie not found"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := NewServer(&tc.service)
			request := httptest.NewRequest(http.MethodGet, "/api/movies/1", nil)
			request.SetPathValue("id", "1")
			response := httptest.NewRecorder()
			if tc.show {
				handler.Show(response, request)
			} else {
				handler.Index(response, request)
			}
			if response.Code != tc.status || response.Body.String() != tc.body {
				t.Fatalf("got %d %q, want %d %q", response.Code, response.Body.String(), tc.status, tc.body)
			}
		})
	}
}
