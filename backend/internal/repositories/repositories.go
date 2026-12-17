package repositories

import "github.com/jackc/pgx/v5/pgxpool"

// Repositories groups the PostgreSQL repositories created for the application.
type Repositories struct {
	Movies   *PostgresMovieRepository
	Users    *PostgresUserRepository
	Sessions *PostgresSessionRepository
}

func NewRepositories(pool *pgxpool.Pool) *Repositories {
	return &Repositories{
		Movies:   NewPostgresMovieRepository(pool),
		Users:    NewPostgresUserRepository(pool),
		Sessions: NewPostgresSessionRepository(pool),
	}
}
