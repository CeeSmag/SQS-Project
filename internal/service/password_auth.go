package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/account"
)

// AccountCookieName holds the built-in sign-in session token. The cookie
// carries only a random token; the session itself is in the database.
const AccountCookieName = "tracker_session"

// userKeyContextKey carries the signed-in user key from Authenticate to later
// lookups in the same request, so the session is read from the store once.
type userKeyContextKey struct{}

// PasswordAuth adapts the built-in accounts to HTTP: it moves the session
// token in and out of an HttpOnly cookie and resolves the signed-in user for
// the auth middleware, page navigation and the tracker.
type PasswordAuth struct {
	accounts *account.Service
	logger   *slog.Logger
}

// NewPasswordAuth returns a PasswordAuth over accounts. A nil logger means
// slog.Default.
func NewPasswordAuth(accounts *account.Service, logger *slog.Logger) *PasswordAuth {
	if logger == nil {
		logger = slog.Default()
	}
	return &PasswordAuth{accounts: accounts, logger: logger}
}

// IsEnabled reports true: when PasswordAuth is wired in, sign-in is required.
func (p *PasswordAuth) IsEnabled() bool {
	return true
}

// Authenticate looks up the session cookie once and, when it names a live
// session, returns the request with the user key attached for UserKey.
func (p *PasswordAuth) Authenticate(r *http.Request) (*http.Request, bool) {
	userKey, ok := p.lookup(r)
	if !ok {
		return r, false
	}
	return r.WithContext(context.WithValue(r.Context(), userKeyContextKey{}, userKey)), true
}

// IsAuthenticated reports whether the request has a live session.
func (p *PasswordAuth) IsAuthenticated(r *http.Request) bool {
	_, ok := p.UserKey(r)
	return ok
}

// UserKey returns the signed-in user's key. It uses the value Authenticate
// attached when present and otherwise reads the session from the store.
func (p *PasswordAuth) UserKey(r *http.Request) (string, bool) {
	if userKey, ok := r.Context().Value(userKeyContextKey{}).(string); ok && userKey != "" {
		return userKey, true
	}
	return p.lookup(r)
}

// SignUp creates an account and signs the browser in. Errors are those of
// account.Service.SignUp.
func (p *PasswordAuth) SignUp(w http.ResponseWriter, r *http.Request, in account.SignUpInput) error {
	token, err := p.accounts.SignUp(r.Context(), in)
	if err != nil {
		return err
	}
	setSessionCookie(w, r, token)
	return nil
}

// LogIn checks the email and password and signs the browser in. Errors are
// those of account.Service.LogIn.
func (p *PasswordAuth) LogIn(w http.ResponseWriter, r *http.Request, email, password string) error {
	token, err := p.accounts.LogIn(r.Context(), email, password)
	if err != nil {
		return err
	}
	setSessionCookie(w, r, token)
	return nil
}

// LogOut ends the stored session and expires the cookie. The cookie is
// expired even when the store fails, and the store error is returned.
func (p *PasswordAuth) LogOut(w http.ResponseWriter, r *http.Request) error {
	defer clearSessionCookie(w, r)

	cookie, err := r.Cookie(AccountCookieName)
	if err != nil {
		return nil
	}
	return p.accounts.LogOut(r.Context(), cookie.Value)
}

// lookup resolves the session cookie. A store failure is logged here and
// treated as signed out, so pages fall back to the sign-in form.
func (p *PasswordAuth) lookup(r *http.Request) (string, bool) {
	cookie, err := r.Cookie(AccountCookieName)
	if err != nil {
		return "", false
	}
	userKey, err := p.accounts.Authenticate(r.Context(), cookie.Value)
	switch {
	case err == nil:
		return userKey, true
	case errors.Is(err, account.ErrNotFound):
		return "", false
	default:
		p.logger.ErrorContext(r.Context(), "session lookup failed", "err", err)
		return "", false
	}
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	// security: Secure follows the request scheme so plain-HTTP local runs keep
	// working; HttpOnly and SameSite=Lax are always set.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure is set whenever the request is HTTPS
		Name:     AccountCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(account.SessionLifetime.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	// security: see setSessionCookie.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure is set whenever the request is HTTPS
		Name:     AccountCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
	})
}
