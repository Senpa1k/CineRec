package repositories

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"app/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestMapUserError(t *testing.T) {
	unrelated := &pgconn.PgError{Code: "23505", ConstraintName: "users_pkey"}
	for _, tc := range []struct {
		name      string
		err, want error
	}{
		{"no rows", pgx.ErrNoRows, models.ErrUserNotFound},
		{"wrapped no rows", fmt.Errorf("query: %w", pgx.ErrNoRows), models.ErrUserNotFound},
		{"duplicate email", &pgconn.PgError{Code: "23505", ConstraintName: "users_email_unique"}, models.ErrUserAlreadyExists},
		{"unrelated unique constraint", unrelated, unrelated},
		{"canceled", context.Canceled, context.Canceled},
		{"nil", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := mapUserError(tc.err); !errors.Is(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFindByIDRejectsInvalidID(t *testing.T) {
	repo := NewPostgresUserRepository(nil)
	for _, id := range []int{0, -1} {
		if _, err := repo.FindByID(context.Background(), id); !errors.Is(err, models.ErrInvalidID) {
			t.Fatalf("id %d: got %v, want ErrInvalidID", id, err)
		}
	}
}
