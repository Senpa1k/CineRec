package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"app/internal/authctx"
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
	CreatedAt time.Time `json:"created_at"`
}

type MeResponse struct {
	ID    int    `json:"id"`
	Email string `json:"email"`
}

type LoginResponse struct {
	AccessToken  string       `json:"access_token"`
	RefreshToken string       `json:"refresh_token"`
	TokenType    string       `json:"token_type"`
	ExpiresIn    int          `json:"expires_in"`
	User         UserResponse `json:"user"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type RefreshResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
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

func (h *Server) Me(w http.ResponseWriter, r *http.Request) {
	userID, ok := authctx.UserIDFromContext(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	user, err := h.services.GetByID(r.Context(), userID)
	if r.Context().Err() != nil {
		return
	}
	if err != nil {
		switch {
		case errors.Is(err, models.ErrUserNotFound):
			httpx.WriteError(w, http.StatusNotFound, "user not found")
		case errors.Is(err, models.ErrInvalidID):
			w.Header().Set("WWW-Authenticate", "Bearer")
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		default:
			slog.Error("failed to get current user", "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}

	if err := httpx.WriteJSON(w, http.StatusOK, MeResponse{ID: user.ID, Email: user.Email}); err != nil {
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

func (h *Server) Refresh(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	req, err := httpx.ReadJSON[RefreshRequest](w, r)
	if err != nil {
		httpx.WriteReadError(w, err)
		return
	}

	if req.RefreshToken == "" {
		httpx.WriteError(w, http.StatusBadRequest, "refresh token empty")
		return
	}

	res, err := h.services.Refresh(r.Context(), req.RefreshToken)
	if r.Context().Err() != nil {
		return
	}

	if err != nil {
		switch {
		case errors.Is(err, models.ErrInvalidRefreshToken):
			httpx.WriteError(w, http.StatusUnauthorized, "invalid refresh token")

		default:
			slog.Error("failed to refresh session", "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
		}

		return
	}

	if err = httpx.WriteJSON(w, http.StatusOK, toRefreshResponse(res)); err != nil {
		slog.Error("failed to write JSON", "error", err)
	}

}

func (h *Server) Logout(w http.ResponseWriter, r *http.Request) {
	req, err := httpx.ReadJSON[LogoutRequest](w, r)
	if err != nil {
		httpx.WriteReadError(w, err)
		return
	}
	if req.RefreshToken == "" {
		httpx.WriteError(w, http.StatusBadRequest, "refresh token empty")
		return
	}

	if err := h.services.Logout(r.Context(), req.RefreshToken); r.Context().Err() != nil {
		return
	} else if err != nil {
		switch {
		case errors.Is(err, models.ErrInvalidRefreshToken):
			httpx.WriteError(w, http.StatusUnauthorized, "invalid refresh token")
		default:
			slog.Error("failed to logout session", "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Server) LogoutAll(w http.ResponseWriter, r *http.Request) {
	userID, ok := authctx.UserIDFromContext(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if err := h.services.LogoutAll(r.Context(), userID); r.Context().Err() != nil {
		return
	} else if err != nil {
		switch {
		case errors.Is(err, models.ErrInvalidID):
			w.Header().Set("WWW-Authenticate", "Bearer")
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		default:
			slog.Error("failed to logout all sessions", "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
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

func toRefreshResponse(result models.LoginResult) RefreshResponse {
	return RefreshResponse{
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    result.ExpiresIn,
	}
}
