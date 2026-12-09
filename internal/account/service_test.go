package account_test

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/account"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/store/memory"
)

const testPassword = "correct horse"

func newService(t *testing.T) *account.Service {
	t.Helper()
	svc, err := account.NewService(memory.New(), account.Options{HashIterations: 1000})
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	return svc
}

func signUp(t *testing.T, svc *account.Service, email string) string {
	t.Helper()
	token, err := svc.SignUp(t.Context(), account.SignUpInput{Name: "Ada", Email: email, Password: testPassword})
	if err != nil {
		t.Fatalf("SignUp(%s) error = %v", email, err)
	}
	return token
}

func TestService_SignUp(t *testing.T) {
	t.Parallel()

	svc := newService(t)
	token := signUp(t, svc, "  Ada@Example.edu ")

	userKey, err := svc.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatalf("Authenticate(new session) error = %v", err)
	}
	if len(userKey) <= len("acct-") || userKey[:5] != "acct-" {
		t.Errorf("user key = %q, want acct- prefix", userKey)
	}

	// The email was trimmed and lower-cased, so another case still collides.
	_, err = svc.SignUp(t.Context(), account.SignUpInput{Name: "Imposter", Email: "ADA@example.edu", Password: testPassword})
	if !errors.Is(err, account.ErrEmailTaken) {
		t.Errorf("SignUp(duplicate) error = %v, want ErrEmailTaken", err)
	}
}

func TestService_SignUp_validation(t *testing.T) {
	t.Parallel()

	long := func(n int) string {
		b := make([]rune, n)
		for i := range b {
			b[i] = 'ş'
		}
		return string(b)
	}

	tests := []struct {
		name       string
		in         account.SignUpInput
		wantField  string
		wantReason string
	}{
		{
			name:       "blank name",
			in:         account.SignUpInput{Name: "  ", Email: "a@example.edu", Password: testPassword},
			wantField:  "name",
			wantReason: account.ReasonRequired,
		},
		{
			name:       "long name",
			in:         account.SignUpInput{Name: long(81), Email: "a@example.edu", Password: testPassword},
			wantField:  "name",
			wantReason: account.ReasonTooLong,
		},
		{
			name:       "missing email",
			in:         account.SignUpInput{Name: "Ada", Password: testPassword},
			wantField:  "email",
			wantReason: account.ReasonRequired,
		},
		{
			name:       "not an email",
			in:         account.SignUpInput{Name: "Ada", Email: "ada.example.edu", Password: testPassword},
			wantField:  "email",
			wantReason: account.ReasonInvalid,
		},
		{
			name:       "display name form",
			in:         account.SignUpInput{Name: "Ada", Email: "Ada <ada@example.edu>", Password: testPassword},
			wantField:  "email",
			wantReason: account.ReasonInvalid,
		},
		{
			name:       "missing password",
			in:         account.SignUpInput{Name: "Ada", Email: "a@example.edu"},
			wantField:  "password",
			wantReason: account.ReasonRequired,
		},
		{
			name:       "short password",
			in:         account.SignUpInput{Name: "Ada", Email: "a@example.edu", Password: "1234567"},
			wantField:  "password",
			wantReason: account.ReasonTooShort,
		},
		{
			name:       "long password",
			in:         account.SignUpInput{Name: "Ada", Email: "a@example.edu", Password: long(129)},
			wantField:  "password",
			wantReason: account.ReasonTooLong,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := newService(t).SignUp(t.Context(), tt.in)
			verr, ok := errors.AsType[*account.ValidationError](err)
			if !ok {
				t.Fatalf("SignUp() error = %v, want *ValidationError", err)
			}
			if verr.Field != tt.wantField || verr.Reason != tt.wantReason {
				t.Errorf("SignUp() error = %s/%s, want %s/%s", verr.Field, verr.Reason, tt.wantField, tt.wantReason)
			}
		})
	}
}

func TestService_LogIn(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		email    string
		password string
		wantErr  error
	}{
		{name: "right password, other case", email: "ADA@example.edu", password: testPassword},
		{name: "wrong password", email: "ada@example.edu", password: "wrong horse", wantErr: account.ErrInvalidCredentials},
		{name: "unknown email", email: "bob@example.edu", password: testPassword, wantErr: account.ErrInvalidCredentials},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc := newService(t)
			signUp(t, svc, "ada@example.edu")

			token, err := svc.LogIn(t.Context(), tt.email, tt.password)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("LogIn() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if _, err := svc.Authenticate(t.Context(), token); err != nil {
				t.Errorf("Authenticate(login token) error = %v", err)
			}
		})
	}
}

func TestService_LogIn_lockout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		svc := newService(t)
		signUp(t, svc, "ada@example.edu")

		for range 5 {
			if _, err := svc.LogIn(t.Context(), "ada@example.edu", "wrong horse"); !errors.Is(err, account.ErrInvalidCredentials) {
				t.Fatalf("LogIn(wrong) error = %v, want ErrInvalidCredentials", err)
			}
		}
		// Locked: even the right password is refused, without checking it.
		if _, err := svc.LogIn(t.Context(), "Ada@example.edu", testPassword); !errors.Is(err, account.ErrTooManyAttempts) {
			t.Fatalf("LogIn(while locked) error = %v, want ErrTooManyAttempts", err)
		}
		// Other emails are unaffected.
		if _, err := svc.LogIn(t.Context(), "bob@example.edu", "x"); !errors.Is(err, account.ErrInvalidCredentials) {
			t.Fatalf("LogIn(other email) error = %v, want ErrInvalidCredentials", err)
		}

		time.Sleep(15 * time.Minute)
		if _, err := svc.LogIn(t.Context(), "ada@example.edu", testPassword); err != nil {
			t.Errorf("LogIn(after window) error = %v, want nil", err)
		}
	})
}

func TestService_Authenticate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		token string
	}{
		{name: "empty", token: ""},
		{name: "not base64", token: "!!!"},
		{name: "wrong length", token: "YWJj"},
		{name: "unknown token", token: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := newService(t).Authenticate(t.Context(), tt.token); !errors.Is(err, account.ErrNotFound) {
				t.Errorf("Authenticate(%q) error = %v, want ErrNotFound", tt.token, err)
			}
		})
	}
}

func TestService_Authenticate_expiry(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		svc := newService(t)
		token := signUp(t, svc, "ada@example.edu")

		time.Sleep(account.SessionLifetime - time.Second)
		if _, err := svc.Authenticate(t.Context(), token); err != nil {
			t.Fatalf("Authenticate(before expiry) error = %v", err)
		}
		time.Sleep(time.Second)
		if _, err := svc.Authenticate(t.Context(), token); !errors.Is(err, account.ErrNotFound) {
			t.Errorf("Authenticate(at expiry) error = %v, want ErrNotFound", err)
		}
	})
}

func TestService_LogOut(t *testing.T) {
	t.Parallel()

	svc := newService(t)
	token := signUp(t, svc, "ada@example.edu")

	if err := svc.LogOut(t.Context(), token); err != nil {
		t.Fatalf("LogOut() error = %v", err)
	}
	if _, err := svc.Authenticate(t.Context(), token); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("Authenticate(after logout) error = %v, want ErrNotFound", err)
	}
	if err := svc.LogOut(t.Context(), "junk"); err != nil {
		t.Errorf("LogOut(junk) error = %v, want nil", err)
	}
}
