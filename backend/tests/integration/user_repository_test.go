package integration

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"app/internal/models"
	"app/internal/repositories"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run only with an explicitly configured test database. All writes are isolated.
func TestPostgresUserRepositoryIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	var token [8]byte
	if _, err := rand.Read(token[:]); err != nil {
		t.Fatal(err)
	}
	schema := "cinerec_users_test_" + hex.EncodeToString(token[:])
	ident := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+ident); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+ident+" CASCADE"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	}()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	migration, err := os.ReadFile("../../migrations/00002_create_users.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(string(migration), "-- +goose Down")
	if !ok {
		t.Fatal("missing Down marker")
	}
	if _, err = pool.Exec(ctx, up, pgx.QueryExecModeSimpleProtocol); err != nil {
		t.Fatalf("users migration Up: %v", err)
	}
	repo := repositories.NewPostgresUserRepository(pool)
	a, err := repo.Create(ctx, models.User{Email: "hedgehog@example.test", PasswordHash: "test-hash-a"})
	if err != nil {
		t.Fatalf("create first user: %v", err)
	}
	b, err := repo.Create(ctx, models.User{Email: "sparrow@example.test", PasswordHash: "test-hash-b"})
	if err != nil {
		t.Fatalf("create second user: %v", err)
	}
	if a.ID <= 0 || b.ID <= 0 || a.ID == b.ID || a.CreatedAt.IsZero() || b.CreatedAt.IsZero() {
		t.Fatal("expected generated IDs and timestamps")
	}
	t.Run("lookup by ID", func(t *testing.T) {
		for _, want := range []models.User{a, b} {
			got, err := repo.FindByID(ctx, want.ID)
			if err != nil || got.ID != want.ID || got.Email != want.Email || got.PasswordHash != "" || !got.CreatedAt.Equal(want.CreatedAt) {
				t.Errorf("profile lookup failed for ID %d: %v", want.ID, err)
			}
		}
	})
	t.Run("lookup by email", func(t *testing.T) {
		for _, want := range []models.User{a, b} {
			got, err := repo.FindByEmail(ctx, strings.ToUpper(want.Email))
			if err != nil || got.ID != want.ID || got.Email != want.Email || got.PasswordHash != want.PasswordHash || !got.CreatedAt.Equal(want.CreatedAt) {
				t.Errorf("case-insensitive lookup failed for ID %d: %v", want.ID, err)
			}
		}
	})
	t.Run("missing ID", func(t *testing.T) {
		if _, err := repo.FindByID(ctx, 999999); !errors.Is(err, models.ErrUserNotFound) {
			t.Errorf("expected ErrUserNotFound, got %v", err)
		}
	})
	t.Run("missing email", func(t *testing.T) {
		if _, err := repo.FindByEmail(ctx, "missing@example.test"); !errors.Is(err, models.ErrUserNotFound) {
			t.Errorf("expected ErrUserNotFound, got %v", err)
		}
	})
	t.Run("case insensitive duplicate", func(t *testing.T) {
		if _, err := repo.Create(ctx, models.User{Email: strings.ToUpper(a.Email), PasswordHash: "another-test-hash"}); !errors.Is(err, models.ErrUserAlreadyExists) {
			t.Errorf("expected ErrUserAlreadyExists, got %v", err)
		}
	})
	t.Run("constraints", func(t *testing.T) {
		for _, v := range []struct{ email, hash string }{{"", "test-hash"}, {"   ", "test-hash"}, {"valid@example.test", ""}, {"valid@example.test", "   "}} {
			if _, err := pool.Exec(ctx, "INSERT INTO users (email,password_hash) VALUES ($1,$2)", v.email, v.hash); err == nil {
				t.Error("expected database constraint error")
			}
		}
	})
	if _, err := pool.Exec(ctx, down, pgx.QueryExecModeSimpleProtocol); err != nil {
		t.Errorf("users migration Down: %v", err)
	}
}
