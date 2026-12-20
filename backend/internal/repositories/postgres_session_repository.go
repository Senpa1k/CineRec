package repositories

import (
	"app/internal/models"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresSessionRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresSessionRepository(pool *pgxpool.Pool) *PostgresSessionRepository {
	return &PostgresSessionRepository{pool: pool}
}

func (r *PostgresSessionRepository) Create(ctx context.Context, session *models.Session) error {
	query, args, err := squirrel.Insert("refresh_sessions").
		Columns("user_id", "refresh_token_hash", "created_at", "expires_at", "revoked_at").
		Values(session.UserID, session.TokenHash[:], session.CreatedAt, session.ExpiresAt, session.RevokedAt).PlaceholderFormat(squirrel.Dollar).ToSql()
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, query, args...)
	return err
}

func (r *PostgresSessionRepository) GetByTokenHash(ctx context.Context, tokenHash [32]byte) (*models.Session, error) {
	query, args, err := squirrel.Select("id", "user_id", "refresh_token_hash", "created_at", "expires_at", "revoked_at").
		From("refresh_sessions").
		Where(squirrel.Eq{"refresh_token_hash": tokenHash[:]}).
		PlaceholderFormat(squirrel.Dollar).
		ToSql()
	if err != nil {
		return nil, err
	}
	var session models.Session
	var storedTokenHash []byte
	err = r.pool.QueryRow(ctx, query, args...).Scan(&session.ID, &session.UserID, &storedTokenHash, &session.CreatedAt, &session.ExpiresAt, &session.RevokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, models.ErrSessionNotFound
		}

		return nil, err
	}
	if len(storedTokenHash) != len(session.TokenHash) {
		return nil, fmt.Errorf("invalid refresh token hash length: got %d, want %d", len(storedTokenHash), len(session.TokenHash))
	}
	copy(session.TokenHash[:], storedTokenHash)

	return &session, nil
}

func (r *PostgresSessionRepository) GetActiveByUserID(ctx context.Context, userID int) ([]*models.Session, error) {
	if userID < 1 {
		return nil, models.ErrInvalidID
	}

	query, args, err := squirrel.Select("id", "user_id", "refresh_token_hash", "created_at", "expires_at", "revoked_at").
		From("refresh_sessions").
		Where(squirrel.Eq{"user_id": userID}).
		Where(squirrel.Eq{"revoked_at": nil}).
		Where(squirrel.Expr("expires_at > now()")).
		OrderBy("created_at DESC", "id DESC").
		PlaceholderFormat(squirrel.Dollar).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build get sessions by user ID query: %w", err)
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("get sessions by user ID: %w", err)
	}
	sessions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*models.Session, error) {
		session := &models.Session{}
		var storedTokenHash []byte
		if err := row.Scan(&session.ID, &session.UserID, &storedTokenHash, &session.CreatedAt, &session.ExpiresAt, &session.RevokedAt); err != nil {
			return nil, fmt.Errorf("scan session: %w", err)
		}
		if len(storedTokenHash) != len(session.TokenHash) {
			return nil, fmt.Errorf("invalid refresh token hash length: got %d, want %d", len(storedTokenHash), len(session.TokenHash))
		}
		copy(session.TokenHash[:], storedTokenHash)
		return session, nil
	})
	if err != nil {
		return nil, fmt.Errorf("collect sessions by user ID: %w", err)
	}
	if sessions == nil {
		sessions = make([]*models.Session, 0)
	}

	return sessions, nil
}

func (r *PostgresSessionRepository) Revoke(ctx context.Context, sessionID int) error {
	query, args, err := squirrel.Update("refresh_sessions").
		Set("revoked_at", time.Now()).
		Where(squirrel.Eq{"id": sessionID}).Where(squirrel.Eq{"revoked_at": nil}).
		PlaceholderFormat(squirrel.Dollar).
		ToSql()
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, query, args...)
	return err
}

func (r *PostgresSessionRepository) RevokeByTokenHash(ctx context.Context, tokenHash [32]byte) error {
	query, args, err := squirrel.Update("refresh_sessions").
		Set("revoked_at", squirrel.Expr("now()")).
		Where(squirrel.Eq{"refresh_token_hash": tokenHash[:]}).
		Where(squirrel.Eq{"revoked_at": nil}).
		PlaceholderFormat(squirrel.Dollar).
		ToSql()
	if err != nil {
		return fmt.Errorf("build revoke session by token hash query: %w", err)
	}

	tag, err := r.pool.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("revoke session by token hash: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return models.ErrSessionNotFound
	}
	return nil
}

func (r *PostgresSessionRepository) RevokeAllByUserID(ctx context.Context, userID int) error {
	if userID < 1 {
		return models.ErrInvalidID
	}

	query, args, err := squirrel.Update("refresh_sessions").
		Set("revoked_at", time.Now()).
		Where(squirrel.Eq{"user_id": userID}).
		Where(squirrel.Eq{"revoked_at": nil}).
		PlaceholderFormat(squirrel.Dollar).
		ToSql()
	if err != nil {
		return fmt.Errorf("build revoke all sessions by user ID query: %w", err)
	}

	if _, err := r.pool.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("revoke all sessions by user ID: %w", err)
	}
	return nil
}

func (r *PostgresSessionRepository) Rotate(
	ctx context.Context,
	oldTokenHash [32]byte,
	newSession models.Session,
) error {
	if newSession.UserID < 1 {
		return models.ErrInvalidID
	}
	if !newSession.ExpiresAt.After(time.Now()) {
		return fmt.Errorf("rotate session: new expiration must be in the future")
	}

	query, args, err := squirrel.Update("refresh_sessions").
		Set("refresh_token_hash", newSession.TokenHash[:]).
		Set("expires_at", newSession.ExpiresAt).
		Where(squirrel.Eq{"refresh_token_hash": oldTokenHash[:]}).
		Where(squirrel.Eq{"user_id": newSession.UserID}).
		Where(squirrel.Eq{"revoked_at": nil}).
		Where(squirrel.Expr("expires_at > now()")).
		PlaceholderFormat(squirrel.Dollar).
		ToSql()
	if err != nil {
		return fmt.Errorf("build rotate session query: %w", err)
	}

	tag, err := r.pool.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("rotate session: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return models.ErrSessionNotFound
	}

	return nil
}
