// Package server wires HTTP routing, security headers, structured request
// logging, panic recovery, optional sign-in middleware, and hardened http.Server
// timeouts. Health endpoints (/healthz and /readyz) are always registered
// before any authentication middleware.
package server

import (
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/handler"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
)

const (
	// ShutdownTimeout is the maximum duration allowed for graceful SIGTERM drain.
	ShutdownTimeout = 20 * time.Second

	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second

	cspPolicy = "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; font-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
)

// AuthGate decides whether a request may reach the application pages.
// Authenticate runs once per request; the request it returns carries what
// later lookups in the same request need, so the session is read only once.
type AuthGate interface {
	IsEnabled() bool
	Authenticate(r *http.Request) (*http.Request, bool)
}

// Compile-time checks that both sign-in services can guard the pages.
var (
	_ AuthGate = (*service.AuthService)(nil)
	_ AuthGate = (*service.PasswordAuth)(nil)
)

// Options groups the dependencies needed to construct the HTTP server.
type Options struct {
	Addr    string
	Assets  fs.FS
	Handler *handler.Handler
	// Auth guards the application pages; nil or disabled means open.
	Auth   AuthGate
	Logger *slog.Logger
}

// New builds a hardened *http.Server with health probes mounted ahead of any
// optional authentication middleware.
func New(opts Options) (*http.Server, error) {
	httpHandler, err := NewHandler(opts)
	if err != nil {
		return nil, err
	}

	return &http.Server{
		Addr:              opts.Addr,
		Handler:           httpHandler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}, nil
}

// NewHandler builds the complete http.Handler chain for serving and testing.
func NewHandler(opts Options) (http.Handler, error) {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	staticFS, err := fs.Sub(opts.Assets, "static")
	if err != nil {
		return nil, fmt.Errorf("mounting static assets: %w", err)
	}

	root := http.NewServeMux()

	// Health probes MUST be registered before any auth middleware so container
	// and platform liveness/readiness checks always return 200 OK.
	root.HandleFunc("GET /healthz", opts.Handler.Healthz)
	root.HandleFunc("GET /readyz", opts.Handler.Readyz)

	// Static self-hosted assets (fonts, CSS, JS, original SVGs).
	fileServer := http.StripPrefix("/static/", http.FileServer(http.FS(staticFS)))
	root.Handle("GET /static/", staticCacheMiddleware(fileServer))

	// Sign-in, sign-up, SSO callback and sign-out routes remain reachable
	// without a session; the callback is where the login proxy returns the
	// one-time ?code=. The POST forms are covered by the CSRF check below.
	root.HandleFunc("GET /login", opts.Handler.Login)
	root.HandleFunc("POST /login", opts.Handler.LoginPost)
	root.HandleFunc("GET /signup", opts.Handler.SignupGet)
	root.HandleFunc("POST /signup", opts.Handler.SignupPost)
	root.HandleFunc("GET "+service.CallbackPath, opts.Handler.AuthCallback)
	root.HandleFunc("GET /logout", opts.Handler.Logout)
	root.HandleFunc("POST /logout", opts.Handler.Logout)

	// Application pages.
	appMux := http.NewServeMux()
	appMux.HandleFunc("GET /", opts.Handler.Home)
	appMux.HandleFunc("GET /chat", opts.Handler.ChatGet)
	appMux.HandleFunc("POST /chat", opts.Handler.ChatPost)
	appMux.HandleFunc("GET /mail", opts.Handler.MailGet)
	appMux.HandleFunc("POST /mail", opts.Handler.MailPost)
	appMux.HandleFunc("GET /app", opts.Handler.App)
	opts.Handler.RegisterTrackerRoutes(appMux)

	var appHandler http.Handler = appMux
	if opts.Auth != nil && opts.Auth.IsEnabled() {
		appHandler = authMiddleware(opts.Auth, appMux)
	}
	root.Handle("/", appHandler)

	// Reject cross-site form posts (CSRF) using the browser's Sec-Fetch-Site
	// and Origin headers; safe methods such as the probes are never blocked.
	chain := http.NewCrossOriginProtection().Handler(root)
	chain = securityHeadersMiddleware(chain)
	chain = loggingMiddleware(logger, chain)
	chain = recoverMiddleware(logger, chain)
	return chain, nil
}

// authMiddleware enforces the app-local session. Browser page loads are sent
// to /login; other requests get 401 so scripts never receive a login page in
// place of the data they asked for. Static assets and probes are registered
// outside this middleware.
func authMiddleware(gate AuthGate, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if signedIn, ok := gate.Authenticate(r); ok {
			next.ServeHTTP(w, signedIn)
			return
		}

		if !strings.Contains(r.Header.Get("Accept"), "text/html") {
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}

		q := url.Values{}
		q.Set("next", r.URL.RequestURI())
		http.Redirect(w, r, "/login?"+q.Encode(), http.StatusFound)
	})
}

func staticCacheMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/static/fonts/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", cspPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func loggingMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{
			ResponseWriter: w,
			status:         http.StatusOK,
		}

		next.ServeHTTP(rec, r)

		logger.InfoContext(
			r.Context(),
			"http request",
			"method", r.Method,
			"path", logSafe(r.URL.Path),
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func recoverMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.ErrorContext(r.Context(), "panic recovered", "panic", rec, "path", logSafe(r.URL.Path))
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// logSafe removes CR and LF from a request-controlled value before it is
// logged, so a crafted URL such as "/x%0A{...}" cannot forge extra log lines
// even if the JSON handler is later swapped for a line-based one.
func logSafe(s string) string {
	s = strings.ReplaceAll(s, "\n", "")
	return strings.ReplaceAll(s, "\r", "")
}
