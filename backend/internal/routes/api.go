package routes

import (
	"log/slog"
	"net/http"
	"time"

	"app/internal/handlers"
	"app/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httplog/v3"
)

const version = "0.1.0"

type Info struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Developer string `json:"developer"`
	Tester    string `json:"tester"`
}

func NewAPIHandler(services handlers.Services, verifier AccessTokenVerifier) http.Handler {
	mux := http.NewServeMux()
	server := handlers.NewServer(services)

	mux.HandleFunc("GET /api/", apiNotFound)
	mux.HandleFunc("GET /api/movies", server.Index)
	mux.Handle("POST /api/movies", requireAccessToken(verifier)(http.HandlerFunc(server.Store)))
	mux.HandleFunc("GET /api/movies/{id}", server.Show)
	mux.HandleFunc("GET /api/version", apiVersion)
	mux.HandleFunc("GET /api/about", about)
	mux.HandleFunc("GET /api/about_native", about)
	mux.HandleFunc("POST /api/auth/register", server.Register)
	mux.HandleFunc("POST /api/auth/login", server.Login)
	mux.HandleFunc("POST /api/auth/refresh", server.Refresh)
	mux.HandleFunc("POST /api/auth/logout", server.Logout)
	mux.Handle("POST /api/auth/logout-all", requireAccessToken(verifier)(http.HandlerFunc(server.LogoutAll)))
	mux.Handle("GET /api/users/me", requireAccessToken(verifier)(http.HandlerFunc(server.Me)))

	return withMiddleware(mux)
}

func apiNotFound(w http.ResponseWriter, _ *http.Request) {
	if err := httpx.WriteJSON(w, http.StatusNotFound, map[string]string{"message": "Not found"}); err != nil {
		slog.Error("failed to write JSON", "error", err)
	}
}

func apiVersion(w http.ResponseWriter, _ *http.Request) {
	if err := httpx.WriteJSON(w, http.StatusOK, map[string]string{"version": version}); err != nil {
		slog.Error("failed to write JSON", "error", err)
	}
}

func about(w http.ResponseWriter, _ *http.Request) {
	info := Info{
		Name:      "CineRec",
		Version:   version,
		Developer: "Hedgehog",
		Tester:    "Sparrow",
	}
	if err := httpx.WriteJSON(w, http.StatusOK, info); err != nil {
		slog.Error("failed to write JSON", "error", err)
	}
}

func withMiddleware(next http.Handler) http.Handler {
	return chi.Chain(
		middleware.RequestID,
		httplog.RequestLogger(slog.Default(), &httplog.Options{
			Level:         slog.LevelInfo,
			RecoverPanics: true,
		}),

		middleware.Timeout(5*time.Second),
	).Handler(next)
}
