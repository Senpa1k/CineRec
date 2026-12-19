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
	before            = 1
	same              = 0
)

type UserRepository interface {
	Create(ctx context.Context, user models.User) (models.User, error)
	FindByID(ctx context.Context, id int) (models.User, error)
	FindByEmail(ctx context.Context, email string) (models.User, error)
}

type TokenIssuer interface {
	IssueAccessToken(userID int) (string, error)
}

type SessionRepository interface {
	Create(ctx context.Context, session *models.Session) error
	GetByTokenHash(ctx context.Context, tokenHash [32]byte) (*models.Session, error)
	Rotate(ctx context.Context, oldTokenHash [32]byte, newSession models.Session) error
	RevokeByTokenHash(ctx context.Context, tokenHash [32]byte) error
	RevokeAllByUserID(ctx context.Context, userID int) error
}

type UserService struct {
	repo            UserRepository
	tokenIssuer     TokenIssuer
	sessionRepo     SessionRepository
	refreshTokenTTL time.Duration
	dummyHash       string
}

func NewUserService(repo UserRepository, tokenIssuer TokenIssuer, sessionRepo SessionRepository, refreshTokenTTL time.Duration) (*UserService, error) {
	if repo == nil {
		return nil, errors.New("missing user repository")
	}
	if tokenIssuer == nil {
		return nil, errors.New("missing token issuer")
	}
	if sessionRepo == nil {
		return nil, errors.New("missing session repository")
	}
	if refreshTokenTTL <= 0 {
		return nil, errors.New("refresh token TTL must be positive")
	}
	dummyHash, err := security.HashPassword(dummyPassword)
	if err != nil {
		return nil, fmt.Errorf("initialize dummy password hash: %w", err)
	}
	return &UserService{
		repo:            repo,
		tokenIssuer:     tokenIssuer,
		sessionRepo:     sessionRepo,
		refreshTokenTTL: refreshTokenTTL,
		dummyHash:       dummyHash,
	}, nil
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

func (s *UserService) GetByID(ctx context.Context, id int) (models.User, error) {
	if err := ctx.Err(); err != nil {
		return models.User{}, err
	}
	if id < 1 {
		return models.User{}, models.ErrInvalidID
	}

	user, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return models.User{}, fmt.Errorf("get user by ID: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return models.User{}, err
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
	accessToken, err := s.tokenIssuer.IssueAccessToken(user.ID)
	if err != nil {
		return models.LoginResult{}, fmt.Errorf("issue access token: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return models.LoginResult{}, err
	}

	refreshToken, err := security.GenerateRefreshToken()
	if err != nil {
		return models.LoginResult{}, fmt.Errorf("generate refresh token: %w", err)
	}
	refreshTokenHash, err := security.HashRefreshToken(refreshToken)
	if err != nil {
		return models.LoginResult{}, fmt.Errorf("hash refresh token: %w", err)
	}

	now := time.Now().UTC()
	session := &models.Session{
		UserID:    user.ID,
		TokenHash: refreshTokenHash,
		CreatedAt: now,
		ExpiresAt: now.Add(s.refreshTokenTTL),
	}
	if err := s.sessionRepo.Create(ctx, session); err != nil {
		return models.LoginResult{}, fmt.Errorf("save refresh session: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return models.LoginResult{}, err
	}

	loginRes := models.LoginResult{
		User:         user,
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int(security.AccessTokenTTL / time.Second),
	}

	return loginRes, nil
}

func (s *UserService) Logout(ctx context.Context, refreshToken string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	refreshTokenHash, err := security.HashRefreshToken(refreshToken)
	if err != nil {
		return models.ErrInvalidRefreshToken
	}

	if err := s.sessionRepo.RevokeByTokenHash(ctx, refreshTokenHash); err != nil {
		if errors.Is(err, models.ErrSessionNotFound) {
			// Logout is idempotent: the session may already be revoked or gone.
			return nil
		}
		return err
	}

	return nil
}

func (s *UserService) LogoutAll(ctx context.Context, userID int) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if userID < 1 {
		return models.ErrInvalidID
	}

	if err := s.sessionRepo.RevokeAllByUserID(ctx, userID); err != nil {
		return err
	}

	return nil
}

func (s *UserService) Refresh(ctx context.Context, refreshToken string) (models.LoginResult, error) {
	if err := ctx.Err(); err != nil {
		return models.LoginResult{}, err
	}

	refreshTokenHash, err := security.HashRefreshToken(refreshToken)
	if err != nil {
		return models.LoginResult{}, models.ErrInvalidRefreshToken
	}

	session, err := s.sessionRepo.GetByTokenHash(ctx, refreshTokenHash)
	if err != nil {
		if errors.Is(err, models.ErrSessionNotFound) {
			return models.LoginResult{}, models.ErrInvalidRefreshToken
		}
		return models.LoginResult{}, err
	}

	if session.RevokedAt != nil || !session.ExpiresAt.After(time.Now()) {
		return models.LoginResult{}, models.ErrInvalidRefreshToken
	}

	newAccessToken, err := s.tokenIssuer.IssueAccessToken(session.UserID)
	if err != nil {
		return models.LoginResult{}, err
	}

	newRefreshToken, err := security.GenerateRefreshToken()
	if err != nil {
		return models.LoginResult{}, fmt.Errorf("Refresh: failed to generate new refresh token: %w", err)
	}

	newRefreshTokenHash, err := security.HashRefreshToken(newRefreshToken)
	if err != nil {
		return models.LoginResult{}, err
	}

	var newSession models.Session

	newSession.UserID = session.UserID
	newSession.TokenHash = newRefreshTokenHash
	newSession.CreatedAt = time.Now()
	newSession.ExpiresAt = newSession.CreatedAt.Add(s.refreshTokenTTL)

	err = s.sessionRepo.Rotate(ctx, refreshTokenHash, newSession)
	if err != nil {
		if errors.Is(err, models.ErrSessionNotFound) {
			return models.LoginResult{}, models.ErrInvalidRefreshToken
		}
		return models.LoginResult{}, err
	}

	var res models.LoginResult

	res.AccessToken = newAccessToken
	res.RefreshToken = newRefreshToken
	res.ExpiresIn = int(security.AccessTokenTTL.Seconds())

	return res, nil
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
