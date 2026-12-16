package security

import (
	"strings"
	"testing"
)

func TestPasswordRoundTrip(t *testing.T) {
	const password = "forest-example-42"
	first, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	second, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	a, b := strings.Split(first, "$"), strings.Split(second, "$")
	if len(a) != 6 || len(b) != 6 {
		t.Fatal("invalid PHC format")
	}
	if a[4] == b[4] || first == second {
		t.Fatal("expected different random salts and hashes")
	}
	for _, tc := range []struct {
		name, password, hash string
		want                 bool
	}{
		{"correct first", password, first, true},
		{"correct second", password, second, true},
		{"wrong", password + "!", first, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ok, err := VerifyPassword(tc.password, tc.hash)
			if err != nil || ok != tc.want {
				t.Fatalf("got (%v, %v), want (%v, nil)", ok, err, tc.want)
			}
		})
	}
}

func TestVerifyPasswordMalformed(t *testing.T) {
	valid, err := HashPassword("test-password-42")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(valid, "$")
	if len(parts) != 6 {
		t.Fatal("invalid PHC format")
	}
	replace := func(index int, value string) string {
		p := append([]string(nil), parts...)
		p[index] = value
		return strings.Join(p, "$")
	}
	for _, tc := range []struct{ name, hash string }{
		{"empty", ""}, {"oversized", strings.Repeat("a", 257)}, {"truncated", "$argon2id$v=19"},
		{"extra component", valid + "$extra"}, {"missing leading separator", valid[1:]},
		{"algorithm", replace(1, "argon2i")}, {"version", replace(2, "v=16")},
		{"incomplete parameters", replace(3, "m=65536,t=3")},
		{"trailing parameters", replace(3, parts[3]+"junk")},
		{"excessive memory", replace(3, "m=4294967295,t=3,p=1")},
		{"zero iterations", replace(3, "m=65536,t=0,p=1")},
		{"zero parallelism", replace(3, "m=65536,t=3,p=0")},
		{"overflow parallelism", replace(3, "m=65536,t=3,p=256")},
		{"salt base64", replace(4, "!")}, {"hash base64", replace(5, "!")},
		{"salt length", replace(4, "YQ")}, {"hash length", replace(5, "YQ")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ok, err := VerifyPassword("test-password-42", tc.hash)
			if err == nil || ok {
				t.Fatalf("expected malformed hash error, got (%v, %v)", ok, err)
			}
		})
	}
}
