// Package handler implements HTTP page and health probe handlers for the
// Faculty PCB Showcase web application.
package handler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/i18n"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/theme"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

const (
	maxFormBodyBytes = 64 << 10 // 64 KiB cap for chat and contact form submissions
)

// ChatClient abstracts AI chat generation so handlers stay decoupled from
// outbound HTTP details.
type ChatClient interface {
	IsConfigured() bool
	Ask(ctx context.Context, prompt string) (string, error)
}

// MailSender abstracts contact form email delivery.
type MailSender interface {
	IsConfigured() bool
	Send(ctx context.Context, msg service.MailMessage) error
}

// AuthState reports optional SSO state for request handling and template nav.
type AuthState interface {
	IsEnabled() bool
	IsAuthenticated(r *http.Request) bool
}

// AuthIdentity reads the signed-in user's VibeHub user_key from the session.
type AuthIdentity interface {
	UserKey(r *http.Request) (string, bool)
}

// AuthFlow builds the VibeHub login and logout redirect addresses.
type AuthFlow interface {
	LoginURL(r *http.Request, next string) string
	LogoutURL(r *http.Request) string
}

// AuthSession creates the app-local session from a login callback code and
// clears it on logout.
type AuthSession interface {
	CompleteLogin(ctx context.Context, w http.ResponseWriter, r *http.Request, code string) (service.Identity, error)
	ClearSession(w http.ResponseWriter, r *http.Request)
}

// AuthProvider composes SSO state, identity, redirects and session operations.
type AuthProvider interface {
	AuthState
	AuthIdentity
	AuthFlow
	AuthSession
}

// TrackerProjects lists, creates and opens tracker projects on behalf of an actor.
type TrackerProjects interface {
	Projects(ctx context.Context, actor tracker.Actor) ([]tracker.ProjectSummary, error)
	CreateProject(ctx context.Context, actor tracker.Actor, in tracker.ProjectInput) (tracker.Project, error)
	Project(ctx context.Context, actor tracker.Actor, projectID int64) (tracker.ProjectDetail, error)
}

// LoginRecorder stores who signed in so managers can add them to projects.
type LoginRecorder interface {
	RecordLogin(ctx context.Context, user tracker.User) error
}

// Tracker is everything the tracker pages need from the tracker service.
type Tracker interface {
	TrackerProjects
	LoginRecorder
}

// ReadinessChecker reports whether a backing dependency can serve traffic.
type ReadinessChecker interface {
	Ping(ctx context.Context) error
}

// Compile-time assertions guaranteeing service types satisfy consumer interfaces.
var (
	_ ChatClient   = (*service.ChatService)(nil)
	_ MailSender   = (*service.MailService)(nil)
	_ AuthProvider = (*service.AuthService)(nil)
	_ Tracker      = (*tracker.Service)(nil)
)

// Deps groups dependencies required to construct a Handler.
type Deps struct {
	Assets     fs.FS
	Components []config.Component
	Chat       ChatClient
	Mail       MailSender
	Auth       AuthProvider
	// Tracker backs the /tracker pages; when nil they answer 404.
	Tracker Tracker
	// Ready is checked by /readyz; nil means always ready.
	Ready ReadinessChecker
	// StoreKind names the tracker storage shown on /app: StorePostgres or
	// StoreMemory.
	StoreKind string
	Logger    *slog.Logger
}

// Tracker storage names for Deps.StoreKind.
const (
	StorePostgres = "postgres"
	StoreMemory   = "memory"
)

// Handler serves HTML pages, form actions, SSO routes, and health probes.
type Handler struct {
	templates    map[string]*template.Template
	assetVersion string
	components   []config.Component
	chat         ChatClient
	mail         MailSender
	auth         AuthProvider
	tracker      Tracker
	ready        ReadinessChecker
	storeKind    string
	logger       *slog.Logger
}

// New compiles page templates from the supplied filesystem and returns a ready
// Handler. It returns an error if any template fails to parse.
func New(deps Deps) (*Handler, error) {
	pages := []string{
		"home.html",
		"chat.html",
		"mail.html",
		"app.html",
		"tracker.html",
		"tracker_project.html",
	}

	compiled := make(map[string]*template.Template, len(pages))
	for _, page := range pages {
		tmpl, err := template.ParseFS(
			deps.Assets,
			"templates/layout.html",
			"templates/"+page,
		)
		if err != nil {
			return nil, fmt.Errorf("parsing template %s: %w", page, err)
		}
		compiled[page] = tmpl
	}

	version, err := assetVersion(deps.Assets)
	if err != nil {
		return nil, err
	}

	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	components := make([]config.Component, len(deps.Components))
	copy(components, deps.Components)

	return &Handler{
		templates:    compiled,
		assetVersion: version,
		components:   components,
		chat:         deps.Chat,
		mail:         deps.Mail,
		auth:         deps.Auth,
		tracker:      deps.Tracker,
		ready:        deps.Ready,
		storeKind:    deps.StoreKind,
		logger:       logger,
	}, nil
}

type baseView struct {
	PageTitle    string
	AssetVersion string
	// ActivePath picks the highlighted nav item; CurrentPath is the page
	// itself, used by the language and theme links so they stay on it.
	ActivePath      string
	CurrentPath     string
	Theme           string // "light", "dark", or "" to follow the system
	T               i18n.Bundle
	AuthEnabled     bool
	IsAuthenticated bool
}

func (h *Handler) resolveBaseView(
	w http.ResponseWriter,
	r *http.Request,
	activePath string,
	pageTitle string,
) baseView {
	lang, fromQuery := i18n.Resolve(r)
	if fromQuery {
		i18n.SetCookie(w, r, lang)
	}

	mode, themeFromQuery := theme.Resolve(r)
	if themeFromQuery {
		theme.SetCookie(w, r, mode)
	}

	authEnabled := h.auth != nil && h.auth.IsEnabled()
	isAuthenticated := h.auth == nil || h.auth.IsAuthenticated(r)

	return baseView{
		PageTitle:       pageTitle,
		AssetVersion:    h.assetVersion,
		ActivePath:      activePath,
		CurrentPath:     r.URL.Path,
		Theme:           mode.Code(),
		T:               i18n.Get(lang),
		AuthEnabled:     authEnabled,
		IsAuthenticated: isAuthenticated,
	}
}

func (h *Handler) render(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	tmplName string,
	data any,
) {
	tmpl, ok := h.templates[tmplName]
	if !ok {
		h.logger.ErrorContext(r.Context(), "template missing", "template", tmplName)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout", data); err != nil {
		h.logger.ErrorContext(r.Context(), "template render failed", "template", tmplName, "err", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if _, err := buf.WriteTo(w); err != nil {
		h.logger.ErrorContext(r.Context(), "writing html response failed", "err", err)
	}
}

// assetVersion returns a short content hash of the embedded CSS, JS, and
// images so templates can reference "/static/...?v=<hash>". Static files are served with
// a one-hour Cache-Control, so without a versioned URL browsers would keep a
// stale stylesheet or image after a deploy that changes the HTML structure.
func assetVersion(assets fs.FS) (string, error) {
	sum := sha256.New()
	for _, pattern := range []string{"static/css/*.css", "static/js/*.js", "static/img/*"} {
		matches, err := fs.Glob(assets, pattern)
		if err != nil {
			return "", fmt.Errorf("listing assets %s: %w", pattern, err)
		}
		for _, name := range matches {
			data, err := fs.ReadFile(assets, name)
			if err != nil {
				return "", fmt.Errorf("reading asset %s: %w", name, err)
			}
			// hash.Hash.Write never returns an error (documented contract).
			sum.Write([]byte(name))
			sum.Write(data)
		}
	}
	return hex.EncodeToString(sum.Sum(nil))[:12], nil
}
