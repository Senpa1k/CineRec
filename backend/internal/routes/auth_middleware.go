package routes

import (
	"net/http"
	"strings"

	"app/internal/authctx"
	"app/internal/httpx"
)

type AccessTokenVerifier interface {
	VerifyAccessToken(rawToken string) (int, error)
}

func requireAccessToken(verifier AccessTokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := bearerToken(r.Header.Values("Authorization"))
			if !ok {
				writeUnauthorized(w)
				return
			}

			userID, err := verifier.VerifyAccessToken(token)
			if err != nil {
				writeUnauthorized(w)
				return
			}

			ctx, err := authctx.WithUserID(r.Context(), userID)
			if err != nil {
				writeUnauthorized(w)
				return
			}

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func bearerToken(values []string) (string, bool) {
	if len(values) != 1 {
		return "", false
	}

	parts := strings.Fields(values[0])
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}

	return parts[1], true
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
}
