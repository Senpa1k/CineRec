package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	memory      = 64 * 1024
	iterations  = 3
	parallelism = 1
	saltLength  = 16
	keyLength   = 32
)

// HashPassword create new argon2 hash password
func HashPassword(password string) (string, error) {
	salt := make([]byte, saltLength)
	_, err := rand.Read(salt)
	if err != nil {
		return "", err
	}

	hash := argon2.IDKey(
		[]byte(password),
		salt,
		iterations,
		memory,
		parallelism,
		keyLength,
	)

	encodedSalt := base64.RawStdEncoding.EncodeToString(salt)
	encodedHash := base64.RawStdEncoding.EncodeToString(hash)

	result := fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		memory,
		iterations,
		parallelism,
		encodedSalt,
		encodedHash,
	)

	return result, nil
}

func VerifyPassword(password, encodedHash string) (bool, error) {
	if len(encodedHash) > 256 {
		return false, errors.New("hash is too long")
	}

	parts := strings.Split(encodedHash, "$")

	if len(parts) != 6 || parts[0] != "" {
		return false, errors.New("invalid hash format")
	}

	if parts[1] != "argon2id" {
		return false, errors.New("unsupported algorithm")
	}

	if parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false, errors.New("unsupported argon2 version")
	}

	var m uint32
	var t uint32
	var p uint8

	n, err := fmt.Sscanf(
		parts[3],
		"m=%d,t=%d,p=%d",
		&m,
		&t,
		&p,
	)

	if err != nil || n != 3 {
		return false, errors.New("invalid hash parameters")
	}

	if parts[3] != fmt.Sprintf("m=%d,t=%d,p=%d", m, t, p) {
		return false, errors.New("invalid parameters format")
	}

	if m != memory || t != iterations || p != parallelism {
		return false, errors.New("unsupported hash parameters")
	}

	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("decode salt: %w", err)
	}

	hash, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("decode hash: %w", err)
	}

	if len(salt) != saltLength || len(hash) != int(keyLength) {
		return false, errors.New("invalid salt or hash length")
	}

	newHash := argon2.IDKey(
		[]byte(password),
		salt,
		t,
		m,
		p,
		keyLength,
	)

	return subtle.ConstantTimeCompare(newHash, hash) == 1, nil
}
