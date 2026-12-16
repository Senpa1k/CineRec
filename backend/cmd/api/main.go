package main

import (
	"app/internal/database"
	"context"
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"app/internal/handlers"
	"app/internal/repositories"
	"app/internal/routes"
	"app/internal/security"
	"app/internal/services"

	"github.com/joho/godotenv"
)

var _ handlers.Services = (*services.Services)(nil)
var _ services.MovieRepository = (*repositories.PostgresMovieRepository)(nil)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	_ = godotenv.Load()
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("missing DATABASE_URL environment variable")
	}

	rawSecret := os.Getenv("JWT_SECRET")
	if rawSecret == "" {
		return errors.New("missing JWT_SECRET environment variable")
	}
	secret, err := base64.StdEncoding.Strict().DecodeString(rawSecret)
	if err != nil {
		return errors.New("JWT_SECRET must be valid Base64")
	}
	tokenManager, err := security.NewTokenManager(secret)
	if err != nil {
		return err
	}

	dbCtx, cancel := context.WithTimeout(ctx, 10*time.Second)

	pool, err := database.NewPostgres(dbCtx, dsn)
	cancel()
	if err != nil {
		return err
	}
	defer pool.Close()

	log.Println("database connection established")
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	repos := repositories.NewRepositories(pool)

	service, err := services.NewServices(repos.Movies, repos.Users, tokenManager)
	if err != nil {
		return err
	}

	handler := routes.NewAPIHandler(service)

	server := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)

	go func() {
		log.Printf("CineRec API listening on %s", addr)
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err

	case <-ctx.Done():
		stop()
		log.Println("Shutting down server...")
	}

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return errors.Join(err, server.Close())
	}

	if err := <-serverErr; !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	log.Println("Server stopped gracefully")

	return nil
}
