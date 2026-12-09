package account

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Password hashes use the standard library's PBKDF2 with HMAC-SHA256, so no
// third-party dependency is needed. The encoded form records the work factor,
// so it can be raised later without breaking stored hashes:
//
//	pbkdf2-sha256$<iterations>$<base64 salt>$<base64 key>
const (
	hashScheme     = "pbkdf2-sha256"
	saltBytes      = 16
	derivedBytes   = 32
	maxIterations  = 10_000_000
	hashFieldCount = 4
)

var errMalformedHash = errors.New("account: malformed password hash")

// hashPassword derives a fresh salted hash of password.
func hashPassword(password string, iterations int) (string, error) {
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generating salt: %w", err)
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, derivedBytes)
	if err != nil {
		return "", fmt.Errorf("deriving password key: %w", err)
	}
	return strings.Join([]string{
		hashScheme,
		strconv.Itoa(iterations),
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	}, "$"), nil
}

// verifyPassword reports whether password matches the encoded hash. The
// comparison is constant-time. A hash that cannot be parsed is an error, not
// a mismatch, because it means the stored data is damaged.
func verifyPassword(password, encoded string) (bool, error) {
	fields := strings.Split(encoded, "$")
	if len(fields) != hashFieldCount || fields[0] != hashScheme {
		return false, errMalformedHash
	}
	iterations, err := strconv.Atoi(fields[1])
	if err != nil || iterations < 1 || iterations > maxIterations {
		return false, errMalformedHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(fields[2])
	if err != nil {
		return false, errMalformedHash
	}
	want, err := base64.RawStdEncoding.DecodeString(fields[3])
	if err != nil || len(want) == 0 {
		return false, errMalformedHash
	}

	got, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(want))
	if err != nil {
		return false, fmt.Errorf("deriving password key: %w", err)
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
