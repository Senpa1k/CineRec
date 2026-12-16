package repositories

import (
	"context"
	"errors"
	"fmt"
	"time"

	"app/internal/models"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresMovieRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresMovieRepository(pool *pgxpool.Pool) *PostgresMovieRepository {
	return &PostgresMovieRepository{pool: pool}
}

func (r *PostgresMovieRepository) CreateBatch(ctx context.Context, movies []models.Movie) error {
	dbContext, cancel := context.WithTimeout(ctx, time.Second*5)
	defer cancel()

	err := pgx.BeginFunc(
		dbContext,
		r.pool,
		func(tx pgx.Tx) error {
			builder := sq.Insert("movies").
				Columns("title", "year").
				PlaceholderFormat(sq.Dollar)

			for _, movie := range movies {
				builder = builder.Values(movie.Title, movie.Year)
			}

			query, args, err := builder.ToSql()
			if err != nil {
				return fmt.Errorf("build movie create batch query: %w", err)
			}

			_, err = tx.Exec(dbContext, query, args...)
			if err != nil {
				return err
			}

			return nil
		})
	if err != nil {
		return mapMovieError(err)
	}

	return nil
}

func (r *PostgresMovieRepository) FindByID(ctx context.Context, id int) (models.Movie, error) {
	const query = `SELECT id, title, year FROM movies WHERE id = $1`

	var movie models.Movie

	err := r.pool.QueryRow(ctx, query, id).Scan(&movie.ID, &movie.Title, &movie.Year)

	if errors.Is(err, pgx.ErrNoRows) {
		return models.Movie{}, models.ErrMovieNotFound
	}

	if err != nil {
		return models.Movie{}, fmt.Errorf("find movie: %w", err)
	}

	return movie, nil
}

func (r *PostgresMovieRepository) Create(ctx context.Context, movie models.Movie) (models.Movie, error) {
	const query = `INSERT INTO movies (title, year) VALUES ($1, $2) returning id, title, year `

	err := r.pool.QueryRow(ctx, query, movie.Title, movie.Year).Scan(&movie.ID, &movie.Title, &movie.Year)

	if err != nil {
		return models.Movie{}, mapMovieError(err)
	}

	return movie, nil
}

func (r *PostgresMovieRepository) List(
	ctx context.Context,
	filters models.MovieFilter,
) ([]models.Movie, error) {
	query, args, err := buildMovieListQuery(filters)
	if err != nil {
		return nil, err
	}

	rows, err := r.pool.Query(
		ctx,
		query,
		args...,
	)
	if err != nil {
		return nil, fmt.Errorf("query movies: %w", err)
	}

	movies, err := pgx.CollectRows(
		rows,
		pgx.RowToStructByName[models.Movie],
	)
	if err != nil {
		return nil, fmt.Errorf("collect movies: %w", err)
	}

	return movies, nil
}

// buildMovieListQuery accepts normalized filters. Check raw ORDER BY fragments
// and pagination bounds again before constructing SQL, even for direct callers.
func buildMovieListQuery(filters models.MovieFilter) (string, []any, error) {
	if filters.Limit < 1 || filters.Limit > 100 {
		return "", nil, models.ErrInvalidLimit
	}
	if filters.Page < 1 || filters.Page > 1_000_000 {
		return "", nil, models.ErrInvalidPage
	}
	var column string
	switch filters.Sort {
	case "id":
		column = "id"
	case "title":
		column = "title"
	case "year":
		column = "year"
	default:
		return "", nil, models.ErrInvalidSort
	}
	var direction string
	switch filters.Order {
	case "asc":
		direction = "ASC"
	case "desc":
		direction = "DESC"
	default:
		return "", nil, models.ErrInvalidOrder
	}

	builder := sq.Select("id", "title", "year").From("movies").PlaceholderFormat(sq.Dollar)
	if filters.Year != 0 {
		builder = builder.Where(sq.Eq{"year": filters.Year})
	}
	if filters.MinYear != 0 {
		builder = builder.Where(sq.GtOrEq{"year": filters.MinYear})
	}
	if filters.MaxYear != 0 {
		builder = builder.Where(sq.LtOrEq{"year": filters.MaxYear})
	}
	if filters.Query != "" {
		builder = builder.Where("strpos(lower(title), lower(?)) > 0", filters.Query)
	}

	builder = builder.OrderBy(column + " " + direction)
	if column != "id" {
		builder = builder.OrderBy("id ASC")
	}
	offset := (filters.Page - 1) * filters.Limit
	builder = builder.Limit(uint64(filters.Limit)).Offset(uint64(offset))

	query, args, err := builder.ToSql()
	if err != nil {
		return "", nil, fmt.Errorf("build movie list query: %w", err)
	}
	return query, args, nil
}

func mapMovieError(err error) error {
	var pgErr *pgconn.PgError

	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			if pgErr.ConstraintName == "movie_title_unique" {
				return models.ErrMovieAlreadyExists
			}

		case "23514":
			switch pgErr.ConstraintName {
			case "movie_title_valid":
				return models.ErrInvalidTitle

			case "movie_year_valid":
				return models.ErrInvalidYear
			}
		}
	}

	return fmt.Errorf("create movie: %w", err)
}
