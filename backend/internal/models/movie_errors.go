package models

import "errors"

var (
	ErrMovieAlreadyExists = errors.New("movie already exists")
	ErrMovieNotFound      = errors.New("movie not found")
	ErrInvalidTitle       = errors.New("invalid title")
	ErrInvalidYear        = errors.New("invalid year")
	ErrInvalidMinYear     = errors.New("invalid min_year")
	ErrInvalidMaxYear     = errors.New("invalid max_year")
	ErrInvalidYearRange   = errors.New("invalid year range")
	ErrInvalidOrder       = errors.New("invalid order")
	ErrInvalidSort        = errors.New("invalid sort")
	ErrInvalidLimit       = errors.New("invalid limit")
	ErrInvalidPage        = errors.New("invalid page")
	ErrEmptyMovieList     = errors.New("empty movie`s list")
)
