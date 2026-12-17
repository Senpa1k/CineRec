package config

import (
	"errors"
	"fmt"
	"os"
	"time"
)

const DefaultRefreshTokenTTL = 30 * 24 * time.Hour

type Config struct {
	DatabaseURL     string
	JWTSecret       string
	HTTPAddr        string
	RefreshTokenTTL time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   os.Getenv("JWT_SECRET"),
		HTTPAddr:    os.Getenv("HTTP_ADDR"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("missing DATABASE_URL environment variable")
	}
	if cfg.JWTSecret == "" {
		return Config{}, errors.New("missing JWT_SECRET environment variable")
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}

	cfg.RefreshTokenTTL = DefaultRefreshTokenTTL
	if rawTTL := os.Getenv("REFRESH_TOKEN_TTL"); rawTTL != "" {
		ttl, err := time.ParseDuration(rawTTL)
		if err != nil {
			return Config{}, fmt.Errorf("invalid REFRESH_TOKEN_TTL: %w", err)
		}
		if ttl <= 0 {
			return Config{}, errors.New("REFRESH_TOKEN_TTL must be positive")
		}
		cfg.RefreshTokenTTL = ttl
	}

	return cfg, nil
}
