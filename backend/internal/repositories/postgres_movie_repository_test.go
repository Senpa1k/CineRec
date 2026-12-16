package repositories

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"app/internal/models"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestBuildMovieListQuery(t *testing.T) {
	for _, tc := range []struct {
		name    string
		filters models.MovieFilter
		sql     string
		args    []any
		err     error
	}{
		{name: "defaults", filters: models.MovieFilter{Limit: 20, Page: 1, Sort: "id", Order: "asc"}, sql: "SELECT id, title, year FROM movies ORDER BY id ASC LIMIT 20 OFFSET 0"},
		{name: "combined", filters: models.MovieFilter{Year: 2014, MinYear: 2000, MaxYear: 2020, Query: "a%_'?", Limit: 2, Page: 2, Sort: "year", Order: "desc"}, sql: "SELECT id, title, year FROM movies WHERE year = $1 AND year >= $2 AND year <= $3 AND strpos(lower(title), lower($4)) > 0 ORDER BY year DESC, id ASC LIMIT 2 OFFSET 2", args: []any{2014, 2000, 2020, "a%_'?"}},
		{name: "id descending", filters: models.MovieFilter{Limit: 10, Page: 3, Sort: "id", Order: "desc"}, sql: "SELECT id, title, year FROM movies ORDER BY id DESC LIMIT 10 OFFSET 20"},
		{name: "title sort", filters: models.MovieFilter{Limit: 1, Page: 1, Sort: "title", Order: "asc"}, sql: "SELECT id, title, year FROM movies ORDER BY title ASC, id ASC LIMIT 1 OFFSET 0"},
		{name: "unsafe sort", filters: models.MovieFilter{Limit: 20, Page: 1, Sort: "invalid SQL", Order: "asc"}, err: models.ErrInvalidSort},
		{name: "unsafe order", filters: models.MovieFilter{Limit: 20, Page: 1, Sort: "id", Order: "invalid SQL"}, err: models.ErrInvalidOrder},
		{name: "negative limit", filters: models.MovieFilter{Limit: -1, Page: 1, Sort: "id", Order: "asc"}, err: models.ErrInvalidLimit},
		{name: "zero page", filters: models.MovieFilter{Limit: 20, Sort: "id", Order: "asc"}, err: models.ErrInvalidPage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sql, args, err := buildMovieListQuery(tc.filters)
			if !errors.Is(err, tc.err) {
				t.Fatalf("got error %v, want %v", err, tc.err)
			}
			if err != nil {
				return
			}
			if sql != tc.sql || (len(args) != 0 || len(tc.args) != 0) && !reflect.DeepEqual(args, tc.args) {
				t.Fatalf("got %q %v, want %q %v", sql, args, tc.sql, tc.args)
			}
		})
	}
}

func TestMapMovieError(t *testing.T) {
	for _, tc := range []struct {
		code, name string
		want       error
	}{
		{"23505", "movie_title_unique", models.ErrMovieAlreadyExists},
		{"23514", "movie_title_valid", models.ErrInvalidTitle},
		{"23514", "movie_year_valid", models.ErrInvalidYear},
		{"23505", "movies_pkey", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := &pgconn.PgError{Code: tc.code, ConstraintName: tc.name}
			got := mapMovieError(fmt.Errorf("db: %w", original))
			if tc.want != nil {
				if !errors.Is(got, tc.want) {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
			} else if !errors.Is(got, original) {
				t.Fatalf("unexpected mapping %v", got)
			}
		})
	}
}
