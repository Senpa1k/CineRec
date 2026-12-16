package services

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"app/internal/models"
	"app/internal/security"
)

const (
	minPasswordLength = 15
	maxPasswordLength = 128
	maxEmailLength    = 254
	dummyPassword     = "cinerec-dummy-password-for-missing-users"
)

type UserRepository interface {
	Create(ctx context.Context, user models.User) (models.User, error)
	FindByID(ctx context.Context, id int) (models.User, error)
	FindByEmail(ctx context.Context, email string) (models.User, error)
}

type TokenIssuer interface {
	IssueAccessToken(userID int) (string, error)
}

type UserService struct {
	repo        UserRepository
	tokenIssuer TokenIssuer
	dummyHash   string
}

func NewUserService(repo UserRepository, tokenIssuer TokenIssuer) (*UserService, error) {
	if tokenIssuer == nil {
		return nil, errors.New("missing token issuer")
	}
	dummyHash, err := security.HashPassword(dummyPassword)
	if err != nil {
		return nil, fmt.Errorf("initialize dummy password hash: %w", err)
	}
	return &UserService{repo: repo, tokenIssuer: tokenIssuer, dummyHash: dummyHash}, nil
}

func (s *UserService) Register(ctx context.Context, email, password string) (models.User, error) {
	if err := ctx.Err(); err != nil {
		return models.User{}, err
	}
	email, err := validateEmail(email)
	if err != nil {
		return models.User{}, err
	}
	if err := validatePassword(password, minPasswordLength); err != nil {
		return models.User{}, err
	}
	passwordHash, err := security.HashPassword(password)
	if err != nil {
		return models.User{}, fmt.Errorf("hash password: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return models.User{}, err
	}
	user, err := s.repo.Create(ctx, models.User{Email: email, PasswordHash: passwordHash})
	if err != nil {
		return models.User{}, fmt.Errorf("register user: %w", err)
	}
	user.PasswordHash = ""
	return user, nil
}

func (s *UserService) authenticate(ctx context.Context, email, password string) (models.User, error) {
	if err := ctx.Err(); err != nil {
		return models.User{}, err
	}
	email, err := validateEmail(email)
	if err != nil {
		return models.User{}, models.ErrInvalidCredentials
	}

	if err := validatePassword(password, 1); err != nil {
		return models.User{}, models.ErrInvalidCredentials
	}
	user, err := s.repo.FindByEmail(ctx, email)
	missing := errors.Is(err, models.ErrUserNotFound)
	if err != nil && !missing {
		return models.User{}, fmt.Errorf("find user for authentication: %w", err)
	}
	hash := user.PasswordHash
	if missing {
		hash = s.dummyHash
	}
	if err := ctx.Err(); err != nil {
		return models.User{}, err
	}
	valid, err := security.VerifyPassword(password, hash)
	if err != nil {
		return models.User{}, fmt.Errorf("verify password: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return models.User{}, err
	}
	// Even an exact match against the dummy hash must never authenticate a user.
	if missing || !valid {
		return models.User{}, models.ErrInvalidCredentials
	}
	user.PasswordHash = ""
	return user, nil
}

func (s *UserService) Login(ctx context.Context, email, password string) (models.LoginResult, error) {
	user, err := s.authenticate(ctx, email, password)
	if err != nil {
		return models.LoginResult{}, err
	}

	if err := ctx.Err(); err != nil {
		return models.LoginResult{}, err
	}
	token, err := s.tokenIssuer.IssueAccessToken(user.ID)
	if err != nil {
		return models.LoginResult{}, fmt.Errorf("issue access token: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return models.LoginResult{}, err
	}

	loginRes := models.LoginResult{
		User:        user,
		AccessToken: token,
		ExpiresIn:   int(security.AccessTokenTTL / time.Second),
	}

	return loginRes, nil
}

func validateEmail(email string) (string, error) {
	if !utf8.ValidString(email) {
		return "", models.ErrInvalidEmail
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) == 0 || len(email) > maxEmailLength {
		return "", models.ErrInvalidEmail
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Name != "" || address.Address != email {
		return "", models.ErrInvalidEmail
	}
	return email, nil
}

func validatePassword(password string, minLength int) error {
	if !utf8.ValidString(password) {
		return models.ErrInvalidPassword
	}
	length := utf8.RuneCountInString(password)
	if length < minLength || length > maxPasswordLength {
		return models.ErrInvalidPassword
	}
	return nil
}
