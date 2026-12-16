package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

const MB = 1 << 20

// WriteJSON writes a JSON response before any final status has been sent.
// If serialization fails, it sends a fixed 500 response and returns the error.
// If writing fails, it returns the error without attempting a second response.
func WriteJSON(w http.ResponseWriter, status int, data any) error {
	body, err := json.Marshal(data)
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, writeErr := w.Write([]byte(`{"message":"Internal server error"}`))
		if writeErr != nil {
			return errors.Join(err, writeErr)
		}
		return err
	}

	w.WriteHeader(status)
	_, err = w.Write(body)
	return err
}

func ReadJSON[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var data T
	var zero T
	body := http.MaxBytesReader(w, r.Body, MB)

	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&data); err != nil {
		return zero, err
	}

	var extra json.RawMessage

	if err := decoder.Decode(&extra); err != nil {
		if errors.Is(err, io.EOF) {
			return data, nil
		}

		return zero, err
	}

	return zero, errors.New("request body must contain one JSON value")
}
