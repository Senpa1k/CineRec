package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"app/internal/httpx"
	"app/internal/models"
)

type UserRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type UserResponse struct {
	ID        int       `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"createdAt"`
}

type LoginResponse struct {
	AccessToken  string       `json:"accessToken"`
	RefreshToken string       `json:"refreshToken"`
	TokenType    string       `json:"tokenType"`
	ExpiresIn    int          `json:"expiresIn"`
	User         UserResponse `json:"user"`
}

func (h *Server) Register(w http.ResponseWriter, r *http.Request) {
	user, err := httpx.ReadJSON[UserRequest](w, r)
	if err != nil {
		httpx.WriteReadError(w, err)
		return
	}

	res, err := h.services.Register(r.Context(), user.Email, user.Password)
	if r.Context().Err() != nil {
		return
	}
	if err != nil {
		switch {
		case errors.Is(err, models.ErrInvalidEmail):
			httpx.WriteError(w, http.StatusUnprocessableEntity, "invalid email")
		case errors.Is(err, models.ErrInvalidPassword):
			httpx.WriteError(w, http.StatusUnprocessableEntity, "invalid password")
		case errors.Is(err, models.ErrUserAlreadyExists):
			httpx.WriteError(w, http.StatusConflict, "user already exists")
		default:
			slog.Error("failed to register user")
			httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
		}

		return
	}

	if err = httpx.WriteJSON(w, http.StatusCreated, toUserResponse(res)); err != nil {
		slog.Error("failed to write JSON", "error", err)
	}
}

func (h *Server) Login(w http.ResponseWriter, r *http.Request) {
	user, err := httpx.ReadJSON[UserRequest](w, r)
	if err != nil {
		httpx.WriteReadError(w, err)
		return
	}

	res, err := h.services.Login(r.Context(), user.Email, user.Password)
	if r.Context().Err() != nil {
		return
	}

	if err != nil {
		switch {
		case errors.Is(err, models.ErrInvalidCredentials):
			httpx.WriteError(w, http.StatusUnauthorized, "invalid credentials")
		default:
			slog.Error("failed to authenticate user")
			httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
		}

		return
	}

	w.Header().Set("Cache-Control", "no-store")
	if err = httpx.WriteJSON(w, http.StatusOK, toLoginResponse(res)); err != nil {
		slog.Error("failed to write JSON", "error", err)
	}
}

func toUserResponse(user models.User) UserResponse {
	return UserResponse{ID: user.ID, Email: user.Email, CreatedAt: user.CreatedAt}
}

func toLoginResponse(result models.LoginResult) LoginResponse {
	return LoginResponse{
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    result.ExpiresIn,
		User:         toUserResponse(result.User),
	}
}
