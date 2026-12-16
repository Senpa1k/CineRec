package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"app/internal/httpx"
	"app/internal/models"
)

func (h *Server) Index(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid query parameters")
		return
	}
	filters, err := parseQuery(query)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	movies, err := h.services.ListWithFilters(r.Context(), filters)
	if r.Context().Err() != nil {
		return
	}
	if err != nil {
		for _, invalid := range []error{
			models.ErrInvalidYear, models.ErrInvalidMinYear, models.ErrInvalidMaxYear,
			models.ErrInvalidYearRange, models.ErrInvalidLimit, models.ErrInvalidPage,
			models.ErrInvalidSort, models.ErrInvalidOrder,
		} {
			if errors.Is(err, invalid) {
				httpx.WriteError(w, http.StatusBadRequest, invalid.Error())
				return
			}
		}
		slog.Error("failed to list movies", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if err := httpx.WriteJSON(w, http.StatusOK, toResponses(movies)); err != nil {
		slog.Error("failed to write JSON", "error", err)
	}
}

func (h *Server) Show(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Invalid ID")
		return
	}

	movie, err := h.services.FindByID(r.Context(), id)
	if r.Context().Err() != nil {
		return
	}
	if err != nil {
		if errors.Is(err, models.ErrMovieNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "Movie not found")
		} else {
			slog.Error("failed to find movie", "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}

	if err := httpx.WriteJSON(w, http.StatusOK, toResponse(movie)); err != nil {
		slog.Error("failed to write JSON", "error", err)
	}
}

func (h *Server) Store(w http.ResponseWriter, r *http.Request) {
	movie, err := httpx.ReadJSON[CreateMovieRequest](w, r)
	if err != nil {
		httpx.WriteReadError(w, err)
		return
	}

	if err := movie.Validate(); err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	created, err := h.services.Create(r.Context(), movie.Title, movie.Year)
	if r.Context().Err() != nil {
		return
	}
	if err != nil {
		switch {
		case errors.Is(err, models.ErrMovieAlreadyExists):
			httpx.WriteError(w, http.StatusConflict, "movie already exists")
		case errors.Is(err, models.ErrInvalidTitle):
			httpx.WriteError(w, http.StatusUnprocessableEntity, "invalid title")
		case errors.Is(err, models.ErrInvalidYear):
			httpx.WriteError(w, http.StatusUnprocessableEntity, "invalid year")
		default:
			slog.Error("failed to create movie", "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}

	if err := httpx.WriteJSON(w, http.StatusCreated, toResponse(created)); err != nil {
		slog.Error("failed to write JSON", "error", err)
	}
}

type CreateMovieRequest struct {
	Title string `json:"title"`
	Year  int    `json:"year"`
}

func (r CreateMovieRequest) Validate() error {
	title := strings.TrimSpace(r.Title)
	if title == "" {
		return errors.New("title is required")
	}

	if utf8.RuneCountInString(title) > 255 {
		return errors.New("title is too long")
	}

	if r.Year < 1888 || r.Year > 2100 {
		return errors.New("invalid year")
	}

	return nil
}

type MovieResponse struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Year  int    `json:"year"`
}

func toResponse(movie models.Movie) MovieResponse {
	return MovieResponse{
		ID:    movie.ID,
		Title: movie.Title,
		Year:  movie.Year,
	}
}

func toResponses(movies []models.Movie) []MovieResponse {
	result := make([]MovieResponse, 0, len(movies))
	for _, movie := range movies {
		result = append(result, toResponse(movie))
	}
	return result
}

// parseQuery validates HTTP representation, not business limits.
// Zero/empty sentinels are reserved for absent parameters at the service boundary.
func parseQuery(query url.Values) (models.MovieFilter, error) {
	var filters models.MovieFilter
	var err error
	filters.Year, err = httpx.QueryInt(query, "year", 0)
	if err != nil || (query.Has("year") && filters.Year == 0) {
		return models.MovieFilter{}, models.ErrInvalidYear
	}
	filters.MinYear, err = httpx.QueryInt(query, "min_year", 0)
	if err != nil || (query.Has("min_year") && filters.MinYear == 0) {
		return models.MovieFilter{}, models.ErrInvalidMinYear
	}
	filters.MaxYear, err = httpx.QueryInt(query, "max_year", 0)
	if err != nil || (query.Has("max_year") && filters.MaxYear == 0) {
		return models.MovieFilter{}, models.ErrInvalidMaxYear
	}
	filters.Limit, err = httpx.QueryInt(query, "limit", 0)
	if err != nil || (query.Has("limit") && filters.Limit == 0) {
		return models.MovieFilter{}, models.ErrInvalidLimit
	}
	filters.Page, err = httpx.QueryInt(query, "page", 0)
	if err != nil || (query.Has("page") && filters.Page == 0) {
		return models.MovieFilter{}, models.ErrInvalidPage
	}
	filters.Sort, err = httpx.QueryString(query, "sort", "")
	if err != nil || (query.Has("sort") && filters.Sort == "") {
		return models.MovieFilter{}, models.ErrInvalidSort
	}
	filters.Order, err = httpx.QueryString(query, "order", "")
	if err != nil || (query.Has("order") && filters.Order == "") {
		return models.MovieFilter{}, models.ErrInvalidOrder
	}
	filters.Query, err = httpx.QueryString(query, "q", "")
	if err != nil {
		return models.MovieFilter{}, errors.New("invalid q")
	}
	return filters, nil
}
