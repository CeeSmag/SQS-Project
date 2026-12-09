package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
)

const (
	// SessionCookieName stores the signed app-local login session.
	SessionCookieName = "vk_session"

	// SessionLifetime bounds how long a login stays valid without signing in again.
	SessionLifetime = 12 * time.Hour

	// CallbackPath is where the VibeHub login proxy returns the browser with a
	// one-time ?code=. It must stay reachable without a session.
	CallbackPath = "/auth/callback"

	defaultAuthTimeout    = 10 * time.Second
	maxTokenResponseBytes = 64 << 10
	sessionKeyBytes       = 32
)

// ErrLoginRejected means the login proxy refused the one-time code (already
// used, expired, or the identity provider was removed). The browser should be
// sent back to the login page; no session is created.
var ErrLoginRejected = errors.New("service: sso login rejected")

// Identity is the subset of the login proxy's token response the app keeps.
// UserKey is the only stable identifier; Email and Name are display data.
type Identity struct {
	UserKey string `json:"user_key"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	IdpID   string `json:"idp_id"`
}

type sessionClaims struct {
	UserKey   string `json:"k"`
	ExpiresAt int64  `json:"e"`
}

// AuthService implements the VibeHub login proxy protocol: redirect to the
// platform login page, exchange the returned one-time code for an identity,
// and keep the result in an HMAC-signed cookie. Signed cookies need no shared
// store, so any replica holding the same SESSION_SECRET can verify them.
// When VK_AUTH_URL or VK_AUTH_PATH is absent, authentication is skipped so
// local runs and first deployments work without SSO wiring.
type AuthService struct {
	cfg            config.Auth
	httpClient     *http.Client
	key            []byte
	isEphemeralKey bool
}

// NewAuthService constructs an AuthService. A nil httpClient gets a client
// with a bounded timeout. Without SessionSecret a random per-process signing
// key is generated; see UsesEphemeralKey.
func NewAuthService(cfg config.Auth, httpClient *http.Client) *AuthService {
	client := httpClient
	if client == nil {
		client = &http.Client{Timeout: defaultAuthTimeout}
	}

	key := []byte(cfg.SessionSecret)
	isEphemeral := len(key) == 0
	if isEphemeral {
		key = make([]byte, sessionKeyBytes)
		// crypto/rand.Read never returns an error on supported platforms
		// (Go 1.24+ aborts the process instead), so a failure is an invariant
		// violation rather than a runtime condition.
		if _, err := rand.Read(key); err != nil {
			panic(fmt.Sprintf("service: generating session key: %v", err))
		}
	}

	return &AuthService{
		cfg:            cfg,
		httpClient:     client,
		key:            key,
		isEphemeralKey: isEphemeral,
	}
}

// IsEnabled reports whether both VK_AUTH_URL and VK_AUTH_PATH are configured.
func (a *AuthService) IsEnabled() bool {
	return a.cfg.IsEnabled()
}

// UsesEphemeralKey reports whether sessions are signed with a random
// per-process key because SESSION_SECRET is unset. Such sessions end when the
// process restarts and are rejected by other replicas.
func (a *AuthService) UsesEphemeralKey() bool {
	return a.isEphemeralKey
}

// IsAuthenticated reports whether the request carries a valid, unexpired
// session cookie signed by this service. Request headers are never trusted:
// the VibeHub edge does not authenticate requests on the app's behalf.
func (a *AuthService) IsAuthenticated(r *http.Request) bool {
	if !a.cfg.IsEnabled() {
		return true
	}

	_, ok := a.UserKey(r)
	return ok
}

// Authenticate reports whether the request carries a valid session. The
// signed cookie is cheap to verify again, so the request is returned as is.
func (a *AuthService) Authenticate(r *http.Request) (*http.Request, bool) {
	return r, a.IsAuthenticated(r)
}

// UserKey returns the VibeHub user_key from the request's valid, unexpired
// session cookie. It reports false when login is off or the cookie is missing,
// forged, tampered with, or expired.
func (a *AuthService) UserKey(r *http.Request) (string, bool) {
	if !a.cfg.IsEnabled() {
		return "", false
	}

	cookie, err := r.Cookie(SessionCookieName)
	if err != nil {
		return "", false
	}
	claims, ok := a.verify(cookie.Value, time.Now())
	if !ok {
		return "", false
	}
	return claims.UserKey, true
}

// LoginURL returns the platform login page address. return_to points at
// CallbackPath on the app's public origin and carries the page route to
// resume after login, reduced by SanitizeNext.
func (a *AuthService) LoginURL(r *http.Request, next string) string {
	if !a.cfg.IsEnabled() {
		return "/"
	}

	callback := url.Values{}
	callback.Set("next", SanitizeNext(next))
	returnTo := a.appOrigin(r) + CallbackPath + "?" + callback.Encode()

	q := url.Values{}
	q.Set("return_to", returnTo)
	return a.proxyURL("login") + "?" + q.Encode()
}

// LogoutURL returns the platform logout address, which ends the SSO session
// and sends the browser back to the app's home page.
func (a *AuthService) LogoutURL(r *http.Request) string {
	if !a.cfg.IsEnabled() {
		return "/"
	}

	q := url.Values{}
	q.Set("return_to", a.appOrigin(r)+"/")
	return a.proxyURL("logout") + "?" + q.Encode()
}

// CompleteLogin exchanges the one-time code from the login proxy callback and,
// on success, sets the signed session cookie and returns the signed-in
// identity. It returns ErrLoginRejected when the proxy refuses the code or
// omits user_key; other errors are transport or protocol failures. With login
// off it does nothing and returns a zero Identity.
func (a *AuthService) CompleteLogin(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	code string,
) (Identity, error) {
	if !a.cfg.IsEnabled() {
		return Identity{}, nil
	}
	if strings.TrimSpace(code) == "" {
		return Identity{}, ErrLoginRejected
	}

	identity, err := a.exchange(ctx, code)
	if err != nil {
		return Identity{}, err
	}

	expiresAt := time.Now().Add(SessionLifetime)
	value, err := a.sign(sessionClaims{
		UserKey:   identity.UserKey,
		ExpiresAt: expiresAt.Unix(),
	})
	if err != nil {
		return Identity{}, err
	}

	// security: Secure follows the request scheme so plain-HTTP local runs keep
	// working; HttpOnly and SameSite=Lax are always set.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure is set whenever the request is HTTPS
		Name:     SessionCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   int(SessionLifetime.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
	})
	return identity, nil
}

// ClearSession expires the local session cookie.
func (a *AuthService) ClearSession(w http.ResponseWriter, r *http.Request) {
	// security: Secure follows the request scheme so plain-HTTP local runs can
	// still expire the cookie; HttpOnly and SameSite=Lax are always set.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure is set whenever the request is HTTPS
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
	})
}

func (a *AuthService) exchange(ctx context.Context, code string) (Identity, error) {
	callCtx, cancel := context.WithTimeout(ctx, defaultAuthTimeout)
	defer cancel()

	form := url.Values{}
	form.Set("code", code)
	req, err := http.NewRequestWithContext(
		callCtx,
		http.MethodPost,
		a.proxyURL("token"),
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return Identity{}, fmt.Errorf("building token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return Identity{}, fmt.Errorf("calling login proxy: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenResponseBytes))
	if err != nil {
		return Identity{}, fmt.Errorf("reading token response: %w", err)
	}

	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode >= http.StatusBadRequest && resp.StatusCode < http.StatusInternalServerError:
		return Identity{}, fmt.Errorf("%w: status %d", ErrLoginRejected, resp.StatusCode)
	default:
		return Identity{}, fmt.Errorf("login proxy returned status %d", resp.StatusCode)
	}

	var identity Identity
	if err := json.Unmarshal(raw, &identity); err != nil {
		return Identity{}, fmt.Errorf("decoding token response: %w", err)
	}
	if strings.TrimSpace(identity.UserKey) == "" {
		return Identity{}, fmt.Errorf("%w: empty user_key", ErrLoginRejected)
	}
	return identity, nil
}

// sign encodes claims as base64url(JSON) "." base64url(HMAC-SHA256).
func (a *AuthService) sign(claims sessionClaims) (string, error) {
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("encoding session: %w", err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	return encoded + "." + base64.RawURLEncoding.EncodeToString(a.mac(encoded)), nil
}

func (a *AuthService) verify(value string, now time.Time) (sessionClaims, bool) {
	encoded, sig, ok := strings.Cut(value, ".")
	if !ok {
		return sessionClaims{}, false
	}
	gotMAC, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(gotMAC, a.mac(encoded)) {
		return sessionClaims{}, false
	}

	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return sessionClaims{}, false
	}
	var claims sessionClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return sessionClaims{}, false
	}

	isValid := claims.UserKey != "" && now.Unix() < claims.ExpiresAt
	return claims, isValid
}

func (a *AuthService) mac(encoded string) []byte {
	h := hmac.New(sha256.New, a.key)
	// hash.Hash.Write never returns an error (documented contract).
	h.Write([]byte(encoded))
	return h.Sum(nil)
}

// proxyURL builds {VK_AUTH_URL}/auth/{VK_AUTH_PATH}/{action}. VK_AUTH_PATH is
// used verbatim, as the platform requires.
func (a *AuthService) proxyURL(action string) string {
	return a.cfg.URL + "/auth/" + a.cfg.Path + "/" + action
}

// appOrigin prefers the platform-injected VK_APP_URL. Without it (no public
// address registered yet) it falls back to the request's own origin; the login
// proxy only accepts return_to values under the service's registered address,
// so a spoofed Host header cannot redirect users elsewhere.
func (a *AuthService) appOrigin(r *http.Request) string {
	if a.cfg.AppURL != "" {
		return a.cfg.AppURL
	}
	scheme := "http"
	if isHTTPS(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// SanitizeNext maps a requested return target to one of the app's own page
// routes, returning "/" for anything else. The result is always a constant
// from a fixed list, never text copied from the request, so no crafted value
// ("//host", "/\host", tabs that browsers strip, percent tricks) can turn the
// post-login redirect into an open redirect. Query strings are dropped; the
// language choice survives in its cookie. Keep the list in step with the GET
// page routes registered in internal/server.
func SanitizeNext(raw string) string {
	path, _, _ := strings.Cut(strings.TrimSpace(raw), "?")
	switch path {
	case "/chat":
		return "/chat"
	case "/mail":
		return "/mail"
	case "/app":
		return "/app"
	case "/tracker":
		return "/tracker"
	default:
		return "/"
	}
}
