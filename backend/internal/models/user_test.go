package models

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUserJSONOmitsPasswordHash(t *testing.T) {
	data, err := json.Marshal(User{Email: "example@example.test", PasswordHash: "private-hash-marker"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "private-hash-marker") {
		t.Fatal("password hash leaked into JSON")
	}
}
