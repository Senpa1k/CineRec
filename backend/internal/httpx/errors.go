package httpx

import (
	"errors"
	"log/slog"
	"net/http"
)

type errorResponse struct {
	Message string `json:"message"`
}

func WriteError(w http.ResponseWriter, status int, message string) {
	response := errorResponse{Message: message}

	if err := WriteJSON(w, status, response); err != nil {
		slog.Error("failed to write JSON", "error", err)
	}
}

func WriteReadError(w http.ResponseWriter, err error) {
	var maxBytesErr *http.MaxBytesError

	if errors.As(err, &maxBytesErr) {
		WriteError(w, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}

	WriteError(w, http.StatusBadRequest, "invalid request body")
}
