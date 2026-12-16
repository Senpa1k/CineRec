package repositories

import (
	"context"
	"errors"
	"fmt"

	"app/internal/models"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresUserRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresUserRepository(pool *pgxpool.Pool) *PostgresUserRepository {
	return &PostgresUserRepository{pool: pool}
}

func (r *PostgresUserRepository) Create(ctx context.Context, user models.User) (models.User, error) {
	query, args, err := sq.Insert("users").
		Columns("email", "password_hash").
		Values(user.Email, user.PasswordHash).
		Suffix("RETURNING id, created_at").
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return models.User{}, fmt.Errorf("build create user query: %w", err)
	}

	err = r.pool.QueryRow(ctx, query, args...).Scan(&user.ID, &user.CreatedAt)
	if err != nil {
		return models.User{}, fmt.Errorf("create user: %w", mapUserError(err))
	}
	return user, nil
}

func (r *PostgresUserRepository) FindByID(ctx context.Context, id int) (models.User, error) {
	if id < 1 {
		return models.User{}, models.ErrInvalidID
	}

	query, args, err := sq.Select("id", "email", "created_at").
		From("users").
		Where(sq.Eq{"id": id}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return models.User{}, fmt.Errorf("build find user by ID query: %w", err)
	}

	var user models.User
	err = r.pool.QueryRow(ctx, query, args...).Scan(&user.ID, &user.Email, &user.CreatedAt)
	if err != nil {
		return models.User{}, fmt.Errorf("find user by ID: %w", mapUserError(err))
	}
	return user, nil
}

func (r *PostgresUserRepository) FindByEmail(ctx context.Context, email string) (models.User, error) {
	query, args, err := sq.Select("id", "email", "password_hash", "created_at").
		From("users").
		Where("lower(email) = lower(?)", email).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return models.User{}, fmt.Errorf("build find user by email query: %w", err)
	}

	var user models.User
	err = r.pool.QueryRow(ctx, query, args...).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.CreatedAt)
	if err != nil {
		return models.User{}, fmt.Errorf("find user by email: %w", mapUserError(err))
	}
	return user, nil
}

func mapUserError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return models.ErrUserNotFound
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_unique" {
		return models.ErrUserAlreadyExists
	}
	return err
}
