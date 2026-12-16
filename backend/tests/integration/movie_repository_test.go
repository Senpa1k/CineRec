package integration

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"app/internal/models"
	"app/internal/repositories"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run against an explicitly supplied test database, in an isolated schema.
func TestPostgresMovieRepositoryIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	defer admin.Close()
	var token [8]byte
	if _, err := rand.Read(token[:]); err != nil {
		t.Fatal(err)
	}
	schema := "cinerec_test_" + hex.EncodeToString(token[:])
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanupCtx, "DROP SCHEMA "+identifier+" CASCADE"); err != nil {
			t.Errorf("cleanup test schema: %v", err)
		}
	}()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.MaxConns = 4
	cfg.MinConns = 0
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	migration, err := os.ReadFile("../../migrations/00001_create_movies.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, _, ok := strings.Cut(string(migration), "-- +goose Down")
	if !ok {
		t.Fatal("missing Down marker")
	}
	if _, err := pool.Exec(ctx, up, pgx.QueryExecModeSimpleProtocol); err != nil {
		t.Fatal(err)
	}
	repo := repositories.NewPostgresMovieRepository(pool)
	for _, m := range []models.Movie{{Title: "The Matrix", Year: 1999}, {Title: "Inception", Year: 2010}, {Title: "Interstellar", Year: 2014}, {Title: "The Prestige", Year: 2006}, {Title: "Shutter Island", Year: 2010}, {Title: "Tenet", Year: 2020}, {Title: "Literal %_ Title", Year: 2022}} {
		if _, err := repo.Create(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	got, err := repo.List(ctx, models.MovieFilter{MinYear: 2000, MaxYear: 2020, Sort: "year", Order: "desc", Limit: 2, Page: 2})
	if err != nil || len(got) != 2 || got[0].Title != "Inception" || got[1].Title != "Shutter Island" {
		t.Fatalf("page: %+v, %v", got, err)
	}
	got, err = repo.List(ctx, models.MovieFilter{Query: "LITERAL %_", Sort: "id", Order: "asc", Limit: 20, Page: 1})
	if err != nil || len(got) != 1 || got[0].Title != "Literal %_ Title" {
		t.Fatalf("literal query: %+v, %v", got, err)
	}
	got, err = repo.List(ctx, models.MovieFilter{Year: 2014, MinYear: 2020, Sort: "id", Order: "asc", Limit: 20, Page: 1})
	if err != nil || len(got) != 0 {
		t.Fatalf("combined conditions: %+v, %v", got, err)
	}
	if _, err := repo.FindByID(ctx, 999999); !errors.Is(err, models.ErrMovieNotFound) {
		t.Fatalf("missing movie: %v", err)
	}
	if _, err := repo.Create(ctx, models.Movie{Title: "Invalid year", Year: 1500}); !errors.Is(err, models.ErrInvalidYear) {
		t.Fatalf("year constraint: %v", err)
	}
	if _, err := repo.Create(ctx, models.Movie{Title: "", Year: 2014}); !errors.Is(err, models.ErrInvalidTitle) {
		t.Fatalf("title constraint: %v", err)
	}
	// A batch must either insert all its movies or leave no partial writes.
	if err := repo.CreateBatch(ctx, []models.Movie{
		{Title: "Batch success A", Year: 2010},
		{Title: "Batch success B", Year: 2014},
	}); err != nil {
		t.Fatalf("create batch: %v", err)
	}
	batchFilters := models.MovieFilter{Query: "Batch success", Sort: "id", Order: "asc", Limit: 20, Page: 1}
	got, err = repo.List(ctx, batchFilters)
	if err != nil || len(got) != 2 || got[0].Title != "Batch success A" || got[1].Title != "Batch success B" {
		t.Fatalf("saved batch: %+v, %v", got, err)
	}
	for _, tc := range []struct {
		name   string
		movies []models.Movie
		want   error
	}{
		{"invalid year", []models.Movie{{Title: "Batch failed year A", Year: 2010}, {Title: "Batch failed year B", Year: 1500}}, models.ErrInvalidYear},
		{"existing title", []models.Movie{{Title: "Batch failed duplicate A", Year: 2010}, {Title: "The Matrix", Year: 1999}}, models.ErrMovieAlreadyExists},
		{"duplicate within batch", []models.Movie{{Title: "Batch failed internal A", Year: 2010}, {Title: "Batch failed internal A", Year: 2014}}, models.ErrMovieAlreadyExists},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := repo.CreateBatch(ctx, tc.movies); !errors.Is(err, tc.want) {
				t.Fatalf("create batch: got %v, want %v", err, tc.want)
			}
			filters := models.MovieFilter{Query: "Batch failed", Sort: "id", Order: "asc", Limit: 20, Page: 1}
			got, err := repo.List(ctx, filters)
			if err != nil || len(got) != 0 {
				t.Fatalf("partial batch persisted: %+v, %v", got, err)
			}
		})
	}
	var wg sync.WaitGroup
	results := make(chan error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := repo.Create(ctx, models.Movie{Title: "Concurrent", Year: 2020})
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, models.ErrMovieAlreadyExists) {
			t.Errorf("duplicate: %v", err)
		}
	}
	if success != 1 {
		t.Errorf("successful inserts: %d, want 1", success)
	}
}
