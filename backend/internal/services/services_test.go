package services

import (
	"context"
	"testing"
	"time"

	"app/internal/models"
)

type movieRepositoryStub struct{}

func (movieRepositoryStub) Create(context.Context, models.Movie) (models.Movie, error) {
	return models.Movie{}, nil
}

func (movieRepositoryStub) List(context.Context, models.MovieFilter) ([]models.Movie, error) {
	return nil, nil
}

func (movieRepositoryStub) FindByID(context.Context, int) (models.Movie, error) {
	return models.Movie{}, nil
}

func TestNewServicesInjectsSessionRepositoryAndRefreshTTL(t *testing.T) {
	sessions := &sessionRepoStub{}
	refreshTokenTTL := 72 * time.Hour

	composed, err := NewServices(
		movieRepositoryStub{},
		&userRepoStub{},
		&tokenIssuerStub{},
		sessions,
		refreshTokenTTL,
	)
	if err != nil {
		t.Fatal(err)
	}
	if composed.UserService.sessionRepo != sessions {
		t.Fatal("session repository was not injected into UserService")
	}
	if composed.UserService.refreshTokenTTL != refreshTokenTTL {
		t.Fatalf("refresh token TTL = %s, want %s", composed.UserService.refreshTokenTTL, refreshTokenTTL)
	}
}
