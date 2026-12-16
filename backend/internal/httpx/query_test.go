package httpx

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestQueryInt(t *testing.T) {
	for _, tc := range []struct {
		name     string
		query    url.Values
		want     int
		wantErr  bool
		parseErr bool
	}{
		{"missing", nil, 10, false, false},
		{"positive", url.Values{"n": {"1995"}}, 1995, false, false},
		{"zero", url.Values{"n": {"0"}}, 0, false, false},
		{"negative", url.Values{"n": {"-12"}}, -12, false, false},
		{"repeated", url.Values{"n": {"1", "2"}}, 10, true, false},
		{"no values", url.Values{"n": nil}, 10, true, false},
		{"empty", url.Values{"n": {""}}, 10, true, true},
		{"invalid", url.Values{"n": {"abc"}}, 10, true, true},
		{"overflow", url.Values{"n": {strings.Repeat("9", 100)}}, 10, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := QueryInt(tc.query, "n", 10)
			if got != tc.want || (err != nil) != tc.wantErr {
				t.Fatalf("got (%d, %v), want (%d, error=%t)", got, err, tc.want, tc.wantErr)
			}
			var numErr *strconv.NumError
			if errors.As(err, &numErr) != tc.parseErr {
				t.Fatalf("unexpected parsing error type: %v", err)
			}
		})
	}
}
