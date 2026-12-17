package integration

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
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
func TestPostgresSessionRepositoryIntegration(t *testing.T) {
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
	schema := "cinerec_sessions_test_" + hex.EncodeToString(token[:])
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatalf("create test schema: %v", err)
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
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open isolated test pool: %v", err)
	}
	defer pool.Close()

	applyMigrationUp(t, ctx, pool, "../../migrations/00002_create_users.sql")
	applyMigrationUp(t, ctx, pool, "../../migrations/00003_create_refresh_sessions.sql")

	userRepo := repositories.NewPostgresUserRepository(pool)
	user, err := userRepo.Create(ctx, models.User{Email: "session-owner@example.test", PasswordHash: "test-hash"})
	if err != nil {
		t.Fatalf("create session owner: %v", err)
	}
	otherUser, err := userRepo.Create(ctx, models.User{Email: "other-session-owner@example.test", PasswordHash: "test-hash"})
	if err != nil {
		t.Fatalf("create other user: %v", err)
	}

	repo := repositories.NewPostgresSessionRepository(pool)
	now := time.Now().UTC().Truncate(time.Microsecond)
	old := createTestSession(t, ctx, repo, user.ID, testTokenHash("old"), now.Add(-3*time.Hour), now.Add(3*time.Hour), nil)
	newest := createTestSession(t, ctx, repo, user.ID, testTokenHash("newest"), now.Add(-time.Hour), now.Add(5*time.Hour), nil)
	revokedAt := now.Add(-30 * time.Minute)
	revoked := createTestSession(t, ctx, repo, user.ID, testTokenHash("revoked"), now.Add(-2*time.Hour), now.Add(4*time.Hour), &revokedAt)
	expired := createTestSession(t, ctx, repo, user.ID, testTokenHash("expired"), now.Add(-48*time.Hour), now.Add(-24*time.Hour), nil)
	other := createTestSession(t, ctx, repo, otherUser.ID, testTokenHash("other-user"), now.Add(-time.Minute), now.Add(time.Hour), nil)

	t.Run("lookup by token hash", func(t *testing.T) {
		got, err := repo.GetByTokenHash(ctx, newest.TokenHash)
		if err != nil {
			t.Fatalf("get session: %v", err)
		}
		if got.ID == 0 || got.UserID != user.ID || got.TokenHash != newest.TokenHash || !got.CreatedAt.Equal(newest.CreatedAt) || !got.ExpiresAt.Equal(newest.ExpiresAt) || got.RevokedAt != nil {
			t.Fatalf("unexpected session: %+v", got)
		}
	})

	t.Run("missing token hash", func(t *testing.T) {
		_, err := repo.GetByTokenHash(ctx, testTokenHash("missing"))
		if !errors.Is(err, models.ErrSessionNotFound) {
			t.Fatalf("got %v, want ErrSessionNotFound", err)
		}
	})

	t.Run("active sessions are newest first", func(t *testing.T) {
		got, err := repo.GetActiveByUserID(ctx, user.ID)
		if err != nil {
			t.Fatalf("get active sessions: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("got %d active sessions, want 2", len(got))
		}
		if got[0].TokenHash != newest.TokenHash || got[1].TokenHash != old.TokenHash {
			t.Fatalf("unexpected session order: newest hash %x, old hash %x", got[0].TokenHash, got[1].TokenHash)
		}
		for _, session := range got {
			if session.RevokedAt != nil || !session.ExpiresAt.After(now) {
				t.Fatalf("returned an inactive session: %+v", session)
			}
		}

		empty, err := repo.GetActiveByUserID(ctx, 999999)
		if err != nil {
			t.Fatalf("get sessions for user without sessions: %v", err)
		}
		if empty == nil || len(empty) != 0 {
			t.Fatalf("got %#v, want a non-nil empty slice", empty)
		}
		if _, err := repo.GetActiveByUserID(ctx, 0); !errors.Is(err, models.ErrInvalidID) {
			t.Fatalf("got %v, want ErrInvalidID", err)
		}
	})

	t.Run("revoke one session", func(t *testing.T) {
		got, err := repo.GetByTokenHash(ctx, old.TokenHash)
		if err != nil {
			t.Fatalf("get session before revoke: %v", err)
		}
		if err := repo.Revoke(ctx, got.ID); err != nil {
			t.Fatalf("revoke session: %v", err)
		}
		got, err = repo.GetByTokenHash(ctx, old.TokenHash)
		if err != nil || got.RevokedAt == nil {
			t.Fatalf("session was not revoked: session=%+v err=%v", got, err)
		}
	})

	t.Run("revoke all user sessions", func(t *testing.T) {
		if err := repo.RevokeAllByUserID(ctx, user.ID); err != nil {
			t.Fatalf("revoke all sessions: %v", err)
		}
		if err := repo.RevokeAllByUserID(ctx, user.ID); err != nil {
			t.Fatalf("repeat revoke all sessions: %v", err)
		}
		for name, session := range map[string]*models.Session{"newest": newest, "revoked": revoked, "expired": expired} {
			got, err := repo.GetByTokenHash(ctx, session.TokenHash)
			if err != nil || got.RevokedAt == nil {
				t.Errorf("%s session was not revoked: session=%+v err=%v", name, got, err)
			}
		}
		gotOther, err := repo.GetByTokenHash(ctx, other.TokenHash)
		if err != nil || gotOther.RevokedAt != nil {
			t.Errorf("other user's session changed: session=%+v err=%v", gotOther, err)
		}
		if err := repo.RevokeAllByUserID(ctx, 0); !errors.Is(err, models.ErrInvalidID) {
			t.Errorf("got %v, want ErrInvalidID", err)
		}
	})
}

func createTestSession(t *testing.T, ctx context.Context, repo *repositories.PostgresSessionRepository, userID int, tokenHash [32]byte, createdAt, expiresAt time.Time, revokedAt *time.Time) *models.Session {
	t.Helper()
	session := &models.Session{
		UserID:    userID,
		TokenHash: tokenHash,
		CreatedAt: createdAt,
		ExpiresAt: expiresAt,
		RevokedAt: revokedAt,
	}
	if err := repo.Create(ctx, session); err != nil {
		t.Fatalf("create session: %v", err)
	}
	return session
}

func testTokenHash(value string) [32]byte {
	return sha256.Sum256([]byte(value))
}

func applyMigrationUp(t *testing.T, ctx context.Context, pool *pgxpool.Pool, path string) {
	t.Helper()
	migration, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read migration %s: %v", path, err)
	}
	up, _, ok := strings.Cut(string(migration), "-- +goose Down")
	if !ok {
		t.Fatalf("migration %s has no Down marker", path)
	}
	if _, err := pool.Exec(ctx, up, pgx.QueryExecModeSimpleProtocol); err != nil {
		t.Fatalf("apply migration %s: %v", path, err)
	}
}
