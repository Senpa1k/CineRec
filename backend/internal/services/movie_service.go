package services

import (
	"context"
	"strings"
	"unicode/utf8"

	"app/internal/models"
)

type MovieRepository interface {
	Create(ctx context.Context, movie models.Movie) (models.Movie, error)

	List(ctx context.Context, filters models.MovieFilter) ([]models.Movie, error)

	FindByID(ctx context.Context, id int) (models.Movie, error)
}

type MovieService struct {
	repo MovieRepository
}

func NewMovieService(repo MovieRepository) *MovieService {
	return &MovieService{
		repo: repo,
	}
}

func (s *MovieService) Create(
	ctx context.Context,
	title string,
	year int,
) (models.Movie, error) {
	title = strings.TrimSpace(title)

	if title == "" || utf8.RuneCountInString(title) > 255 {
		return models.Movie{}, models.ErrInvalidTitle
	}

	if year < 1888 || year > 2100 {
		return models.Movie{}, models.ErrInvalidYear
	}

	movie := models.Movie{
		Title: title,
		Year:  year,
	}

	return s.repo.Create(ctx, movie)
}

func (s *MovieService) List(ctx context.Context) ([]models.Movie, error) {
	return s.ListWithFilters(ctx, models.MovieFilter{})
}

func (s *MovieService) ListWithFilters(
	ctx context.Context,
	filters models.MovieFilter,
) ([]models.Movie, error) {
	if filters.Year != 0 && (filters.Year < 1888 || filters.Year > 2100) {
		return nil, models.ErrInvalidYear
	}
	if filters.MinYear != 0 && (filters.MinYear < 1888 || filters.MinYear > 2100) {
		return nil, models.ErrInvalidMinYear
	}
	if filters.MaxYear != 0 && (filters.MaxYear < 1888 || filters.MaxYear > 2100) {
		return nil, models.ErrInvalidMaxYear
	}
	if filters.MinYear != 0 && filters.MaxYear != 0 && filters.MinYear > filters.MaxYear {
		return nil, models.ErrInvalidYearRange
	}

	if filters.Limit == 0 {
		filters.Limit = 20
	}
	if filters.Limit < 1 || filters.Limit > 100 {
		return nil, models.ErrInvalidLimit
	}

	if filters.Page == 0 {
		filters.Page = 1
	}
	if filters.Page < 1 || filters.Page > 1_000_000 {
		return nil, models.ErrInvalidPage
	}

	switch filters.Sort {
	case "":
		filters.Sort = "id"
	case "id", "title", "year":
	default:
		return nil, models.ErrInvalidSort
	}

	switch filters.Order {
	case "":
		filters.Order = "asc"
	case "asc", "desc":
	default:
		return nil, models.ErrInvalidOrder
	}

	return s.repo.List(ctx, filters)
}

func (s *MovieService) FindByID(
	ctx context.Context,
	id int,
) (models.Movie, error) {
	return s.repo.FindByID(ctx, id)
}
