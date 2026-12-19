package handlers

import (
	"app/internal/models"
	"context"
)

type Movies interface {
	ListWithFilters(ctx context.Context, filters models.MovieFilter) ([]models.Movie, error)

	FindByID(ctx context.Context, id int) (models.Movie, error)

	Create(ctx context.Context, title string, year int) (models.Movie, error)
}

type User interface {
	Register(ctx context.Context, email, password string) (models.User, error)
	GetByID(ctx context.Context, id int) (models.User, error)

	Login(ctx context.Context, email, password string) (models.LoginResult, error)
	Logout(ctx context.Context, refreshToken string) error
	LogoutAll(ctx context.Context, userID int) error

	Refresh(ctx context.Context, refreshToken string) (models.LoginResult, error)
}

type Services interface {
	Movies
	User
}

type Server struct {
	services Services
}

func NewServer(services Services) *Server {
	return &Server{services: services}
}
