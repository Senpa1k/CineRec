package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteJSONSuccess(t *testing.T) {
	w := httptest.NewRecorder()
	err := WriteJSON(w, http.StatusCreated, map[string]int{"id": 3})
	if err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusCreated || w.Body.String() != `{"id":3}` {
		t.Fatalf("unexpected response: %d %s", w.Code, w.Body.String())
	}
	if got := w.Result().Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
}

func TestWriteJSONMarshalError(t *testing.T) {
	w := httptest.NewRecorder()
	err := WriteJSON(w, http.StatusOK, make(chan int))
	var unsupported *json.UnsupportedTypeError
	if !errors.As(err, &unsupported) {
		t.Fatalf("expected serialization error, got %v", err)
	}
	if w.Code != http.StatusInternalServerError || w.Body.String() != `{"message":"Internal server error"}` {
		t.Fatalf("unexpected response: %d %s", w.Code, w.Body.String())
	}
	if got := w.Result().Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
}

type failingWriter struct {
	*httptest.ResponseRecorder
	err         error
	statusCalls int
	writeCalls  int
}

func (w *failingWriter) WriteHeader(status int) {
	w.statusCalls++
	w.ResponseRecorder.WriteHeader(status)
}

func (w *failingWriter) Write([]byte) (int, error) {
	w.writeCalls++
	return 0, w.err
}

func TestWriteJSONWriteError(t *testing.T) {
	writeErr := errors.New("write failed")
	for _, tc := range []struct {
		name         string
		data         any
		status       int
		marshalFails bool
	}{
		{"normal response", "ok", http.StatusOK, false},
		{"fallback response", make(chan int), http.StatusInternalServerError, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &failingWriter{ResponseRecorder: httptest.NewRecorder(), err: writeErr}
			err := WriteJSON(w, http.StatusOK, tc.data)
			if !errors.Is(err, writeErr) {
				t.Fatalf("expected write error, got %v", err)
			}
			var unsupported *json.UnsupportedTypeError
			if errors.As(err, &unsupported) != tc.marshalFails {
				t.Fatalf("unexpected serialization error state: %v", err)
			}
			if w.Code != tc.status || w.statusCalls != 1 || w.writeCalls != 1 {
				t.Fatalf("status=%d header calls=%d write calls=%d", w.Code, w.statusCalls, w.writeCalls)
			}
		})
	}
}

func TestReadJSONSuccess(t *testing.T) {
	type Payload struct {
		Title string `json:"title"`
		Year  int    `json:"year"`
	}

	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"title":"Interstellar","year":2014}`))

	response := httptest.NewRecorder()

	got, err := ReadJSON[Payload](response, request)

	if err != nil {
		t.Fatal(err)
	}

	want := Payload{
		Title: "Interstellar",
		Year:  2014,
	}

	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestReadJSON(t *testing.T) {
	type Payload struct {
		Title string `json:"title"`
		Year  int    `json:"year"`
	}

	valid := `{"year":2014}`
	tests := []struct {
		name            string
		body            string
		want            Payload
		wantErr         bool
		wantMaxBytesErr bool
	}{
		{
			name: "valid JSON",
			body: valid,
			want: Payload{Year: 2014},
		},
		{
			name: "empty object",
			body: `{}`,
		},
		{
			name: "exactly at size limit",
			body: valid + strings.Repeat(" ", MB-len(valid)),
			want: Payload{Year: 2014},
		},
		{
			name:    "invalid JSON",
			body:    `{`,
			wantErr: true,
		},
		{
			name:    "wrong field type",
			body:    `{"title":"Interstellar","year":"2014"}`,
			wantErr: true,
		},
		{
			name:    "unknown field",
			body:    `{"year":2014,"id":1}`,
			wantErr: true,
		},
		{
			name:    "multiple JSON values",
			body:    `{"year":2014} {}`,
			wantErr: true,
		},
		{
			name:    "empty body",
			body:    "",
			wantErr: true,
		},
		{
			name:    "invalid trailing data",
			body:    valid + " garbage",
			wantErr: true,
		},
		{
			name:            "oversized JSON",
			body:            `{"title":"` + strings.Repeat("a", MB) + `","year":2014}`,
			wantErr:         true,
			wantMaxBytesErr: true,
		},
		{
			name:            "oversized trailing whitespace",
			body:            valid + strings.Repeat(" ", MB-len(valid)+1),
			wantErr:         true,
			wantMaxBytesErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(
				http.MethodPost,
				"/",
				strings.NewReader(tc.body),
			)

			response := httptest.NewRecorder()

			got, err := ReadJSON[Payload](response, request)

			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}

			var maxBytesErr *http.MaxBytesError
			if errors.As(err, &maxBytesErr) != tc.wantMaxBytesErr {
				t.Fatalf("unexpected size error: %v", err)
			}
			if tc.wantMaxBytesErr && maxBytesErr.Limit != MB {
				t.Fatalf("limit = %d, want %d", maxBytesErr.Limit, MB)
			}

			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
