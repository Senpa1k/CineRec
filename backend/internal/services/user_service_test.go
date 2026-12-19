package services

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"app/internal/models"
	"app/internal/security"
)

type userRepoStub struct {
	created                       models.User
	found                         models.User
	foundByID                     models.User
	createErr, findErr, findIDErr error
	createCalls, findCalls        int
	findIDCalls                   int
	findID                        int
	email                         string
}

type sessionRepoStub struct {
	created         *models.Session
	foundSession    *models.Session
	rotated         *models.Session
	createErr       error
	lookupErr       error
	rotateErr       error
	revokeHashErr   error
	revokeAllErr    error
	createCalls     int
	lookupCalls     int
	rotateCalls     int
	revokeHashCalls int
	revokeAllCalls  int
	lookupHash      [32]byte
	rotatedOldHash  [32]byte
	revokedHash     [32]byte
	revokedUserID   int
}

func (r *sessionRepoStub) Create(_ context.Context, session *models.Session) error {
	r.createCalls++
	copy := *session
	r.created = &copy
	return r.createErr
}

func (r *sessionRepoStub) GetByTokenHash(_ context.Context, tokenHash [32]byte) (*models.Session, error) {
	r.lookupCalls++
	r.lookupHash = tokenHash
	return r.foundSession, r.lookupErr
}

func (r *sessionRepoStub) Rotate(_ context.Context, oldTokenHash [32]byte, newSession models.Session) error {
	r.rotateCalls++
	r.rotatedOldHash = oldTokenHash
	r.rotated = &newSession
	return r.rotateErr
}

func (r *sessionRepoStub) RevokeByTokenHash(_ context.Context, tokenHash [32]byte) error {
	r.revokeHashCalls++
	r.revokedHash = tokenHash
	return r.revokeHashErr
}

func (r *sessionRepoStub) RevokeAllByUserID(_ context.Context, userID int) error {
	r.revokeAllCalls++
	r.revokedUserID = userID
	return r.revokeAllErr
}

func (r *userRepoStub) Create(_ context.Context, u models.User) (models.User, error) {
	r.createCalls++
	r.created = u
	u.ID = 42
	return u, r.createErr
}
func (r *userRepoStub) FindByID(_ context.Context, id int) (models.User, error) {
	r.findIDCalls++
	r.findID = id
	return r.foundByID, r.findIDErr
}
func (r *userRepoStub) FindByEmail(_ context.Context, email string) (models.User, error) {
	r.findCalls++
	r.email = email
	return r.found, r.findErr
}
func newTestUserService(t *testing.T, repo UserRepository) *UserService {
	t.Helper()
	svc, err := NewUserService(repo, &tokenIssuerStub{}, &sessionRepoStub{}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestValidateEmail(t *testing.T) {
	for _, tc := range []struct {
		name, input, want string
		invalid           bool
	}{
		{"normalized", "  Sparrow@Forest.Test  ", "sparrow@forest.test", false},
		{"empty", "", "", true}, {"malformed", "sparrow@", "", true},
		{"display name", "Sparrow <sparrow@forest.test>", "", true},
		{"angle brackets", "<sparrow@forest.test>", "", true},
		{"too many bytes", strings.Repeat("я", 125) + "@a.test", "", true},
		{"too long", strings.Repeat("a", 255) + "@a.test", "", true},
		{"invalid UTF8", "a\xff@forest.test", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := validateEmail(tc.input)
			if tc.invalid {
				if !errors.Is(err, models.ErrInvalidEmail) {
					t.Fatalf("want invalid email, got %v", err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}
func TestValidatePassword(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		min         int
		invalid     bool
	}{
		{"14 runes", strings.Repeat("ё", 14), 15, true}, {"15 runes", strings.Repeat("ё", 15), 15, false},
		{"128 runes", strings.Repeat("ё", 128), 15, false}, {"129 runes", strings.Repeat("ё", 129), 15, true},
		{"legacy login", "old", 1, false}, {"empty login", "", 1, true}, {"invalid UTF8", "\xff", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validatePassword(tc.input, tc.min)
			if (err != nil) != tc.invalid {
				t.Fatalf("unexpected result %v", err)
			}
		})
	}
}
func TestUserServiceRegister(t *testing.T) {
	repo := &userRepoStub{}
	svc := newTestUserService(t, repo)
	ctx := context.Background()
	password := "  Лесной пароль 123  "
	got, err := svc.Register(ctx, " SPARROW@FOREST.TEST ", password)
	if err != nil || got.ID != 42 || got.Email != "sparrow@forest.test" || got.PasswordHash != "" {
		t.Fatalf("registration failed: %v", err)
	}
	if repo.created.PasswordHash == "" || repo.created.PasswordHash == password {
		t.Fatal("repository must receive a hash")
	}
	valid, err := security.VerifyPassword(password, repo.created.PasswordHash)
	if err != nil || !valid {
		t.Fatal("original password was modified or hashed incorrectly")
	}
	valid, err = security.VerifyPassword(strings.TrimSpace(password), repo.created.PasswordHash)
	if err != nil || valid {
		t.Fatal("password whitespace was not preserved")
	}
	if repo.findCalls != 0 {
		t.Fatal("unexpected preliminary lookup")
	}
	if _, err := svc.Register(ctx, "invalid", password); !errors.Is(err, models.ErrInvalidEmail) {
		t.Fatalf("invalid email: %v", err)
	}
	if _, err := svc.Register(ctx, "sparrow@forest.test", "short"); !errors.Is(err, models.ErrInvalidPassword) {
		t.Fatalf("invalid password: %v", err)
	}
	if repo.createCalls != 1 {
		t.Fatal("invalid inputs reached repository")
	}
	repo.createErr = fmt.Errorf("duplicate: %w", models.ErrUserAlreadyExists)
	if _, err := svc.Register(ctx, "sparrow@forest.test", password); !errors.Is(err, models.ErrUserAlreadyExists) {
		t.Fatalf("duplicate error: %v", err)
	}
}

func TestUserServiceGetByID(t *testing.T) {
	repo := &userRepoStub{foundByID: models.User{
		ID:           42,
		Email:        "sparrow@forest.test",
		PasswordHash: "private-hash-marker",
	}}
	svc := newTestUserService(t, repo)

	got, err := svc.GetByID(context.Background(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 42 || got.Email != "sparrow@forest.test" || got.PasswordHash != "" {
		t.Fatalf("unexpected user result: %+v", got)
	}
	if repo.findIDCalls != 1 || repo.findID != 42 {
		t.Fatalf("repository calls/user ID = %d/%d, want 1/42", repo.findIDCalls, repo.findID)
	}

	repo.findIDErr = models.ErrUserNotFound
	if _, err := svc.GetByID(context.Background(), 42); !errors.Is(err, models.ErrUserNotFound) {
		t.Fatalf("missing user error = %v, want ErrUserNotFound", err)
	}
	if _, err := svc.GetByID(context.Background(), 0); !errors.Is(err, models.ErrInvalidID) {
		t.Fatalf("invalid ID error = %v, want ErrInvalidID", err)
	}
	if repo.findIDCalls != 2 {
		t.Fatalf("invalid ID reached repository: calls=%d, want 2", repo.findIDCalls)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.GetByID(ctx, 42); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled context error = %v, want context.Canceled", err)
	}
	if repo.findIDCalls != 2 {
		t.Fatalf("canceled request reached repository: calls=%d, want 2", repo.findIDCalls)
	}
}

func TestUserServiceAuthenticate(t *testing.T) {
	hash, err := security.HashPassword("old")
	if err != nil {
		t.Fatal(err)
	}
	repo := &userRepoStub{found: models.User{ID: 42, Email: "sparrow@forest.test", PasswordHash: hash}}
	svc := newTestUserService(t, repo)
	ctx := context.Background()
	got, err := svc.authenticate(ctx, " SPARROW@FOREST.TEST ", "old")
	if err != nil || got.ID != 42 || got.PasswordHash != "" || repo.email != "sparrow@forest.test" {
		t.Fatalf("legacy password login failed: %v", err)
	}
	if _, err := svc.authenticate(ctx, "sparrow@forest.test", "wrong"); !errors.Is(err, models.ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	for _, v := range []struct{ email, password string }{{"bad", "old"}, {"sparrow@forest.test", ""}, {"sparrow@forest.test", strings.Repeat("a", 129)}} {
		if _, err := svc.authenticate(ctx, v.email, v.password); !errors.Is(err, models.ErrInvalidCredentials) {
			t.Fatalf("invalid login: %v", err)
		}
	}
	if repo.findCalls != 2 {
		t.Fatal("invalid login reached repository")
	}
	repo.findErr = fmt.Errorf("lookup: %w", models.ErrUserNotFound)
	if _, err := svc.authenticate(ctx, "missing@forest.test", dummyPassword); !errors.Is(err, models.ErrInvalidCredentials) {
		t.Fatalf("dummy match must fail: %v", err)
	}
	// A broken dummy hash must be detected, proving the missing-user branch verifies it.
	saved := svc.dummyHash
	svc.dummyHash = "corrupt"
	if _, err := svc.authenticate(ctx, "missing@forest.test", "old"); err == nil || errors.Is(err, models.ErrInvalidCredentials) {
		t.Fatalf("dummy verification was skipped: %v", err)
	}
	svc.dummyHash = saved
	if _, err := svc.authenticate(ctx, "missing@forest.test", "old"); !errors.Is(err, models.ErrInvalidCredentials) {
		t.Fatalf("missing user: %v", err)
	}
	dbErr := errors.New("database unavailable")
	repo.findErr = dbErr
	if _, err := svc.authenticate(ctx, "sparrow@forest.test", "old"); !errors.Is(err, dbErr) {
		t.Fatalf("database failure hidden: %v", err)
	}
	repo.findErr = nil
	repo.found.PasswordHash = "corrupt"
	if _, err := svc.authenticate(ctx, "sparrow@forest.test", "old"); err == nil || errors.Is(err, models.ErrInvalidCredentials) {
		t.Fatalf("corrupt hash: %v", err)
	}
}
func TestUserServiceCanceledContext(t *testing.T) {
	repo := &userRepoStub{}
	svc := newTestUserService(t, repo)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.Register(ctx, "sparrow@forest.test", "forest-password-42"); !errors.Is(err, context.Canceled) {
		t.Fatalf("register: %v", err)
	}
	if _, err := svc.authenticate(ctx, "sparrow@forest.test", "old"); !errors.Is(err, context.Canceled) {
		t.Fatalf("authenticate: %v", err)
	}
	if repo.createCalls != 0 || repo.findCalls != 0 {
		t.Fatal("canceled operation reached repository")
	}
}

type tokenIssuerStub struct {
	calls  int
	userID int
	err    error
}

func (s *tokenIssuerStub) IssueAccessToken(id int) (string, error) {
	s.calls++
	s.userID = id
	if s.err != nil {
		return "", s.err
	}
	return "test-access-token", nil
}

func TestUserServiceLogin(t *testing.T) {
	ctx := context.Background()
	password := "forest-example-password"
	hash, err := security.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	repo := &userRepoStub{found: models.User{ID: 42, Email: "sparrow@forest.test", PasswordHash: hash}}
	issuer := &tokenIssuerStub{}
	sessions := &sessionRepoStub{}
	refreshTokenTTL := 72 * time.Hour
	svc, err := NewUserService(repo, issuer, sessions, refreshTokenTTL)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("successful login", func(t *testing.T) {
		got, err := svc.Login(ctx, " SPARROW@FOREST.TEST ", password)
		if err != nil {
			t.Fatal(err)
		}
		if got.User.ID != 42 || got.User.PasswordHash != "" || got.AccessToken != "test-access-token" || got.RefreshToken == "" || issuer.userID != 42 || issuer.calls != 1 {
			t.Fatal("wrong login result or issuer arguments")
		}
		if got.ExpiresIn != 900 {
			t.Errorf("ExpiresIn must be integer seconds (900), got %T", got.ExpiresIn)
		}
		decodedRefreshToken, err := base64.RawURLEncoding.DecodeString(got.RefreshToken)
		if err != nil || len(decodedRefreshToken) != 32 {
			t.Fatalf("refresh token is not unpadded URL-safe base64 of 32 bytes: %v", err)
		}
		wantHash, err := security.HashRefreshToken(got.RefreshToken)
		if err != nil || sessions.created == nil || sessions.created.TokenHash != wantHash {
			t.Fatalf("session does not contain refresh token hash: session=%+v err=%v", sessions.created, err)
		}
		if sessions.created.UserID != repo.found.ID || sessions.created.CreatedAt.IsZero() || sessions.created.ExpiresAt.Sub(sessions.created.CreatedAt) != refreshTokenTTL {
			t.Fatalf("session fields or configured lifetime are wrong: %+v", sessions.created)
		}
		if sessions.createCalls != 1 {
			t.Fatalf("session create calls = %d, want 1", sessions.createCalls)
		}
	})
	t.Run("wrong password never issues token", func(t *testing.T) {
		before := issuer.calls
		sessionCalls := sessions.createCalls
		got, err := svc.Login(ctx, "sparrow@forest.test", "wrong")
		if !errors.Is(err, models.ErrInvalidCredentials) || got.AccessToken != "" || got.RefreshToken != "" || issuer.calls != before || sessions.createCalls != sessionCalls {
			t.Fatal("invalid credentials did not prevent issuance")
		}
	})
	t.Run("missing account never issues token", func(t *testing.T) {
		before := issuer.calls
		sessionCalls := sessions.createCalls
		repo.findErr = models.ErrUserNotFound
		defer func() { repo.findErr = nil }()
		got, err := svc.Login(ctx, "missing@forest.test", password)
		if !errors.Is(err, models.ErrInvalidCredentials) || got.AccessToken != "" || got.RefreshToken != "" || issuer.calls != before || sessions.createCalls != sessionCalls {
			t.Fatal("missing user did not prevent issuance")
		}
	})
	t.Run("issuer error", func(t *testing.T) {
		issuer.err = errors.New("signing failed")
		defer func() { issuer.err = nil }()
		got, err := svc.Login(ctx, "sparrow@forest.test", password)
		if !errors.Is(err, issuer.err) || got.AccessToken != "" {
			t.Fatal("signing failure did not propagate")
		}
	})
	t.Run("session persistence error returns no tokens", func(t *testing.T) {
		dbErr := errors.New("postgres private error")
		sessions.createErr = dbErr
		defer func() { sessions.createErr = nil }()
		got, err := svc.Login(ctx, "sparrow@forest.test", password)
		if !errors.Is(err, dbErr) || got.AccessToken != "" || got.RefreshToken != "" {
			t.Fatalf("persistence failure returned tokens or lost error: result=%+v err=%v", got, err)
		}
	})
}

func TestUserServiceRefreshClassifiesInvalidTokens(t *testing.T) {
	validToken, err := security.GenerateRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	storeErr := errors.New("postgres unavailable")

	for _, tc := range []struct {
		name      string
		token     string
		session   *models.Session
		lookupErr error
		rotateErr error
		wantErr   error
	}{
		{name: "malformed token", token: "malformed", wantErr: models.ErrInvalidRefreshToken},
		{name: "unknown token", token: validToken, lookupErr: models.ErrSessionNotFound, wantErr: models.ErrInvalidRefreshToken},
		{name: "revoked session", token: validToken, session: &models.Session{UserID: 1, ExpiresAt: now.Add(time.Hour), RevokedAt: &now}, wantErr: models.ErrInvalidRefreshToken},
		{name: "expired session", token: validToken, session: &models.Session{UserID: 1, ExpiresAt: now.Add(-time.Second)}, wantErr: models.ErrInvalidRefreshToken},
		{name: "concurrent rotation lost", token: validToken, session: &models.Session{UserID: 1, ExpiresAt: now.Add(time.Hour)}, rotateErr: models.ErrSessionNotFound, wantErr: models.ErrInvalidRefreshToken},
		{name: "storage failure remains internal", token: validToken, lookupErr: storeErr, wantErr: storeErr},
		{name: "rotation storage failure remains internal", token: validToken, session: &models.Session{UserID: 1, ExpiresAt: now.Add(time.Hour)}, rotateErr: storeErr, wantErr: storeErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sessions := &sessionRepoStub{foundSession: tc.session, lookupErr: tc.lookupErr, rotateErr: tc.rotateErr}
			svc, err := NewUserService(&userRepoStub{}, &tokenIssuerStub{}, sessions, time.Hour)
			if err != nil {
				t.Fatal(err)
			}

			_, err = svc.Refresh(context.Background(), tc.token)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Refresh error = %v, want errors.Is(_, %v)", err, tc.wantErr)
			}
			if errors.Is(err, models.ErrInvalidRefreshToken) && err.Error() != models.ErrInvalidRefreshToken.Error() {
				t.Fatalf("invalid-token error exposed internal detail: %v", err)
			}
		})
	}
}

func TestUserServiceRefreshRotatesSession(t *testing.T) {
	oldToken, err := security.GenerateRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	oldHash, err := security.HashRefreshToken(oldToken)
	if err != nil {
		t.Fatal(err)
	}
	createdAt := time.Now().Add(-time.Hour)
	sessions := &sessionRepoStub{foundSession: &models.Session{
		ID:        17,
		UserID:    42,
		TokenHash: oldHash,
		CreatedAt: createdAt,
		ExpiresAt: time.Now().Add(time.Hour),
	}}
	issuer := &tokenIssuerStub{}
	ttl := 24 * time.Hour
	svc, err := NewUserService(&userRepoStub{}, issuer, sessions, ttl)
	if err != nil {
		t.Fatal(err)
	}

	got, err := svc.Refresh(context.Background(), oldToken)
	if err != nil {
		t.Fatal(err)
	}
	newHash, err := security.HashRefreshToken(got.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if got.AccessToken != "test-access-token" || got.RefreshToken == oldToken || got.ExpiresIn != 900 {
		t.Fatalf("unexpected refresh result: %+v", got)
	}
	if sessions.lookupCalls != 1 || sessions.lookupHash != oldHash || sessions.rotateCalls != 1 || sessions.rotatedOldHash != oldHash {
		t.Fatalf("unexpected repository calls: lookups=%d rotates=%d", sessions.lookupCalls, sessions.rotateCalls)
	}
	if sessions.rotated == nil || sessions.rotated.UserID != 42 || sessions.rotated.TokenHash != newHash || sessions.rotated.CreatedAt.IsZero() || sessions.rotated.ExpiresAt.Sub(sessions.rotated.CreatedAt) != ttl {
		t.Fatalf("repository received incorrect rotated session: %+v", sessions.rotated)
	}
}

func TestUserServiceLogout(t *testing.T) {
	refreshToken, err := security.GenerateRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	wantHash, err := security.HashRefreshToken(refreshToken)
	if err != nil {
		t.Fatal(err)
	}
	sessions := &sessionRepoStub{}
	svc, err := NewUserService(&userRepoStub{}, &tokenIssuerStub{}, sessions, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.Logout(context.Background(), refreshToken); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if sessions.revokeHashCalls != 1 || sessions.revokedHash != wantHash || sessions.lookupCalls != 0 {
		t.Fatalf("unexpected repository calls: revoke=%d hash=%x lookup=%d", sessions.revokeHashCalls, sessions.revokedHash, sessions.lookupCalls)
	}

	if err := svc.Logout(context.Background(), "malformed-token"); !errors.Is(err, models.ErrInvalidRefreshToken) {
		t.Fatalf("malformed token error = %v, want ErrInvalidRefreshToken", err)
	}
	if sessions.revokeHashCalls != 1 {
		t.Fatalf("malformed token reached repository: calls=%d, want 1", sessions.revokeHashCalls)
	}

	sessions.revokeHashErr = models.ErrSessionNotFound
	if err := svc.Logout(context.Background(), refreshToken); err != nil {
		t.Fatalf("repeated Logout must be idempotent, got %v", err)
	}

	storeErr := errors.New("postgres unavailable")
	sessions.revokeHashErr = storeErr
	if err := svc.Logout(context.Background(), refreshToken); !errors.Is(err, storeErr) {
		t.Fatalf("storage error = %v, want %v", err, storeErr)
	}
}

func TestUserServiceLogoutAll(t *testing.T) {
	sessions := &sessionRepoStub{}
	svc, err := NewUserService(&userRepoStub{}, &tokenIssuerStub{}, sessions, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.LogoutAll(context.Background(), 42); err != nil {
		t.Fatalf("LogoutAll: %v", err)
	}
	if sessions.revokeAllCalls != 1 || sessions.revokedUserID != 42 {
		t.Fatalf("repository calls/user ID = %d/%d, want 1/42", sessions.revokeAllCalls, sessions.revokedUserID)
	}

	if err := svc.LogoutAll(context.Background(), 0); !errors.Is(err, models.ErrInvalidID) {
		t.Fatalf("invalid user ID error = %v, want ErrInvalidID", err)
	}
	if sessions.revokeAllCalls != 1 {
		t.Fatalf("invalid user ID reached repository: calls=%d, want 1", sessions.revokeAllCalls)
	}

	storeErr := errors.New("postgres unavailable")
	sessions.revokeAllErr = storeErr
	if err := svc.LogoutAll(context.Background(), 42); !errors.Is(err, storeErr) {
		t.Fatalf("storage error = %v, want %v", err, storeErr)
	}
}
