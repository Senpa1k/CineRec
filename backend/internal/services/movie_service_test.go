package services_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"app/internal/models"
	"app/internal/services"
)

type repositoryStub struct {
	filters     models.MovieFilter
	listCalls   int
	created     models.Movie
	createCalls int
	err         error
}

func (r *repositoryStub) Create(ctx context.Context, movie models.Movie) (models.Movie, error) {
	if err := ctx.Err(); err != nil {
		return models.Movie{}, err
	}
	r.createCalls++
	if r.err != nil {
		return models.Movie{}, r.err
	}
	r.created = movie
	movie.ID = 42
	return movie, nil
}
func (r *repositoryStub) List(ctx context.Context, filters models.MovieFilter) ([]models.Movie, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.listCalls++
	r.filters = filters
	return nil, r.err
}
func (r *repositoryStub) FindByID(ctx context.Context, id int) (models.Movie, error) {
	if err := ctx.Err(); err != nil {
		return models.Movie{}, err
	}
	if r.err != nil {
		return models.Movie{}, r.err
	}
	return models.Movie{}, models.ErrMovieNotFound
}

func TestMovieServiceFilters(t *testing.T) {
	defaults := models.MovieFilter{Limit: 20, Page: 1, Sort: "id", Order: "asc"}
	custom := models.MovieFilter{Year: 2014, MinYear: 2000, MaxYear: 2020, Query: "a%_", Limit: 5, Page: 2, Sort: "year", Order: "desc"}
	for _, tc := range []struct {
		name     string
		in, want models.MovieFilter
		err      error
	}{
		{name: "defaults", want: defaults},
		{name: "combined filters", in: custom, want: custom},
		{name: "optional min year", in: models.MovieFilter{MinYear: 2000}, want: models.MovieFilter{MinYear: 2000, Limit: 20, Page: 1, Sort: "id", Order: "asc"}},
		{name: "optional max year", in: models.MovieFilter{MaxYear: 2020}, want: models.MovieFilter{MaxYear: 2020, Limit: 20, Page: 1, Sort: "id", Order: "asc"}},
		{name: "maximum page and limit", in: models.MovieFilter{Limit: 100, Page: 1_000_000}, want: models.MovieFilter{Limit: 100, Page: 1_000_000, Sort: "id", Order: "asc"}},
		{name: "negative limit", in: models.MovieFilter{Limit: -1}, err: models.ErrInvalidLimit},
		{name: "large limit", in: models.MovieFilter{Limit: 101}, err: models.ErrInvalidLimit},
		{name: "negative page", in: models.MovieFilter{Page: -1}, err: models.ErrInvalidPage},
		{name: "large page", in: models.MovieFilter{Page: 1_000_001}, err: models.ErrInvalidPage},
		{name: "invalid year", in: models.MovieFilter{Year: 1500}, err: models.ErrInvalidYear},
		{name: "invalid min", in: models.MovieFilter{MinYear: 1500}, err: models.ErrInvalidMinYear},
		{name: "invalid max", in: models.MovieFilter{MaxYear: 2101}, err: models.ErrInvalidMaxYear},
		{name: "reversed range", in: models.MovieFilter{MinYear: 2020, MaxYear: 2000}, err: models.ErrInvalidYearRange},
		{name: "invalid sort", in: models.MovieFilter{Sort: "unknown"}, err: models.ErrInvalidSort},
		{name: "invalid order", in: models.MovieFilter{Order: "unknown"}, err: models.ErrInvalidOrder},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &repositoryStub{}
			svc := services.NewMovieService(repo)
			_, err := svc.ListWithFilters(context.Background(), tc.in)
			if !errors.Is(err, tc.err) {
				t.Fatalf("got error %v, want %v", err, tc.err)
			}
			if tc.err != nil {
				if repo.listCalls != 0 {
					t.Fatal("invalid filter reached repository")
				}
			} else if repo.listCalls != 1 || repo.filters != tc.want {
				t.Fatalf("got %+v (%d calls), want %+v", repo.filters, repo.listCalls, tc.want)
			}
		})
	}
}

func TestMovieServiceCreateValidation(t *testing.T) {
	repo := &repositoryStub{}
	svc := services.NewMovieService(repo)
	ctx := context.Background()
	for _, tc := range []struct {
		title string
		year  int
		err   error
	}{
		{" ", 2014, models.ErrInvalidTitle},
		{strings.Repeat("a", 256), 2014, models.ErrInvalidTitle},
		{"Interstellar", 0, models.ErrInvalidYear},
		{"Interstellar", 2101, models.ErrInvalidYear},
	} {
		if _, err := svc.Create(ctx, tc.title, tc.year); !errors.Is(err, tc.err) {
			t.Fatalf("got %v, want %v", err, tc.err)
		}
	}
	if repo.createCalls != 0 {
		t.Fatal("invalid movie reached repository")
	}
	movie, err := svc.Create(ctx, "  Interstellar  ", 2014)
	if err != nil || movie.ID != 42 || repo.created.Title != "Interstellar" {
		t.Fatalf("got %+v, %v; stored %+v", movie, err, repo.created)
	}
	repo.err = models.ErrMovieAlreadyExists
	if _, err := svc.Create(ctx, "Interstellar", 2014); !errors.Is(err, models.ErrMovieAlreadyExists) {
		t.Fatal(err)
	}
}

func TestMovieServiceCancellation(t *testing.T) {
	svc := services.NewMovieService(&repositoryStub{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.Create(ctx, "Interstellar", 2014); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := svc.List(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := svc.FindByID(ctx, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := svc.FindByID(context.Background(), 999); !errors.Is(err, models.ErrMovieNotFound) {
		t.Fatal(err)
	}
}
