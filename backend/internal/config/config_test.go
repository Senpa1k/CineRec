package config

import (
	"testing"
	"time"
)

func setRequiredConfig(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://example.test/cinerec")
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("HTTP_ADDR", "")
}

func TestLoadRefreshTokenTTL(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		setRequiredConfig(t)
		t.Setenv("REFRESH_TOKEN_TTL", "")

		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.RefreshTokenTTL != 30*24*time.Hour {
			t.Fatalf("TTL = %s, want 720h", cfg.RefreshTokenTTL)
		}
		if cfg.HTTPAddr != ":8080" {
			t.Fatalf("HTTP address = %q, want :8080", cfg.HTTPAddr)
		}
	})

	t.Run("configured duration", func(t *testing.T) {
		setRequiredConfig(t)
		t.Setenv("REFRESH_TOKEN_TTL", "72h")

		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.RefreshTokenTTL != 72*time.Hour {
			t.Fatalf("TTL = %s, want 72h", cfg.RefreshTokenTTL)
		}
	})
}

func TestLoadRejectsInvalidRefreshTokenTTL(t *testing.T) {
	for _, rawTTL := range []string{"invalid", "0s", "-1h"} {
		t.Run(rawTTL, func(t *testing.T) {
			setRequiredConfig(t)
			t.Setenv("REFRESH_TOKEN_TTL", rawTTL)

			if _, err := Load(); err == nil {
				t.Fatal("expected invalid REFRESH_TOKEN_TTL error")
			}
		})
	}
}
