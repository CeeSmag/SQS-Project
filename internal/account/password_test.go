package account

import (
	"strings"
	"testing"
)

const testIterations = 1000

func TestHashPassword(t *testing.T) {
	t.Parallel()

	first, err := hashPassword("correct horse", testIterations)
	if err != nil {
		t.Fatalf("hashPassword() error = %v", err)
	}
	second, err := hashPassword("correct horse", testIterations)
	if err != nil {
		t.Fatalf("hashPassword() error = %v", err)
	}

	if !strings.HasPrefix(first, "pbkdf2-sha256$1000$") {
		t.Errorf("hashPassword() = %q, want pbkdf2-sha256$1000$ prefix", first)
	}
	if strings.Contains(first, "correct horse") {
		t.Error("hashPassword() output contains the password")
	}
	if first == second {
		t.Error("two hashes of the same password are equal, want distinct salts")
	}
}

func TestVerifyPassword(t *testing.T) {
	t.Parallel()

	stored, err := hashPassword("correct horse", testIterations)
	if err != nil {
		t.Fatalf("hashPassword() error = %v", err)
	}

	tests := []struct {
		name     string
		password string
		encoded  string
		want     bool
		wantErr  bool
	}{
		{name: "right password", password: "correct horse", encoded: stored, want: true},
		{name: "wrong password", password: "correct horsE", encoded: stored},
		{name: "empty password", password: "", encoded: stored},
		{name: "unknown scheme", password: "x", encoded: "bcrypt$10$abc$def", wantErr: true},
		{name: "too few fields", password: "x", encoded: "pbkdf2-sha256$1000$abc", wantErr: true},
		{name: "zero iterations", password: "x", encoded: "pbkdf2-sha256$0$YWJj$ZGVm", wantErr: true},
		{name: "huge iterations", password: "x", encoded: "pbkdf2-sha256$99999999$YWJj$ZGVm", wantErr: true},
		{name: "bad salt", password: "x", encoded: "pbkdf2-sha256$1000$!!$ZGVm", wantErr: true},
		{name: "empty key", password: "x", encoded: "pbkdf2-sha256$1000$YWJj$", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := verifyPassword(tt.password, tt.encoded)
			if (err != nil) != tt.wantErr {
				t.Fatalf("verifyPassword() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("verifyPassword() = %v, want %v", got, tt.want)
			}
		})
	}
}
