// Package handler implements the HTTP pages, form actions, JSON API and health
// probes of CEE Tracker.
package handler

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ceesmag/sqs-project/internal/account"
	"github.com/ceesmag/sqs-project/internal/config"
	"github.com/ceesmag/sqs-project/internal/i18n"
	"github.com/ceesmag/sqs-project/internal/service"
	"github.com/ceesmag/sqs-project/internal/theme"
	"github.com/ceesmag/sqs-project/internal/tracker"
)

const (
	maxFormBodyBytes = 64 << 10 // 64 KiB cap for chat and contact form submissions

	displayTimeLayout = "2006-01-02 15:04"
	displayDateLayout = "2006-01-02"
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

// AccountFlow signs users up, in and out with the app's own accounts.
type AccountFlow interface {
	SignUp(w http.ResponseWriter, r *http.Request, in account.SignUpInput) error
	LogIn(w http.ResponseWriter, r *http.Request, email, password string) error
	LogOut(w http.ResponseWriter, r *http.Request) error
}

// AccountProvider is the built-in email and password sign-in: session state
// plus the account flow.
type AccountProvider interface {
	AuthState
	AuthIdentity
	AccountFlow
}

// signInState is what pages need to know about the visitor, whichever
// sign-in is active.
type signInState interface {
	AuthState
	AuthIdentity
}

// ReadinessChecker reports whether a backing dependency can serve traffic.
type ReadinessChecker interface {
	Ping(ctx context.Context) error
}

// Compile-time assertions guaranteeing service types satisfy consumer interfaces.
var (
	_ ChatClient      = (*service.ChatService)(nil)
	_ MailSender      = (*service.MailService)(nil)
	_ AuthProvider    = (*service.AuthService)(nil)
	_ AccountProvider = (*service.PasswordAuth)(nil)
)

// Deps groups dependencies required to construct a Handler.
type Deps struct {
	Assets     fs.FS
	Components []config.Component
	Chat       ChatClient
	Mail       MailSender
	// Auth is the VibeHub SSO login; Accounts is the built-in email and
	// password sign-in. At most one is used: Accounts wins when both are
	// set, and with neither every visitor is the local user.
	Auth     AuthProvider
	Accounts AccountProvider
	// Tracker backs the /tracker pages and the tracker API; when nil they
	// answer 404. Tests use the real service over the memory store, so no
	// interface is needed.
	Tracker *tracker.Service
	// Ready is checked by /readyz; nil means always ready.
	Ready ReadinessChecker
	// StoreKind names the tracker storage shown on /app: StorePostgres or
	// StoreMemory.
	StoreKind string
	// Location is the time zone tracker pages show times in; nil means UTC.
	// The machine-readable datetime attributes are always UTC.
	Location *time.Location
	Logger   *slog.Logger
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
	accounts     AccountProvider
	tracker      *tracker.Service
	ready        ReadinessChecker
	storeKind    string
	logger       *slog.Logger
}

// New compiles page templates from the supplied filesystem and returns a ready
// Handler. It returns an error if any template fails to parse.
func New(deps Deps) (*Handler, error) {
	pages := []string{
		"dashboard.html",
		"chat.html",
		"mail.html",
		"app.html",
		"login.html",
		"signup.html",
		"tracker.html",
		"tracker_project.html",
		"tracker_members.html",
		"tracker_settings.html",
		"tracker_epic.html",
		"tracker_requirements.html",
		"tracker_requirement.html",
		"tracker_testcases.html",
		"tracker_testcase.html",
		"tracker_sprints.html",
		"tracker_sprint.html",
		"tracker_run.html",
		"tracker_board.html",
		"error.html",
	}

	funcs := displayFuncs(cmp.Or(deps.Location, time.UTC))
	compiled := make(map[string]*template.Template, len(pages))
	for _, page := range pages {
		files := []string{"templates/layout.html", "templates/" + page}
		if strings.HasPrefix(page, "tracker_") {
			// Project pages share their header and tabs.
			files = append(files, "templates/tracker_common.html")
		}
		if page == "dashboard.html" || page == "tracker_project.html" {
			files = append(files, "templates/brief.html")
		}
		tmpl, err := template.New("layout.html").Funcs(funcs).ParseFS(deps.Assets, files...)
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
		accounts:     deps.Accounts,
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
	// Notice confirms the form post that led to this page, once.
	Notice noticeView
	// Nav lists the signed-in user's active projects for the sidebar.
	Nav          []navProject
	UserName     string
	UserInitials string
	// RoleCode is the user's role in the open project, "" elsewhere.
	RoleCode string
}

// navProject is one project link in the sidebar.
type navProject struct {
	ID       int64
	Name     string
	IsActive bool
	// Pages are the open project's pages, listed under its name.
	Pages []tabLink
}

// openProject lists the project's pages in the sidebar. A project that the
// capped list leaves out, or that is archived, is added to it.
func (v *baseView) openProject(project tracker.ProjectDetail, pages []tabLink) {
	v.RoleCode = project.Role.Code()
	i := slices.IndexFunc(v.Nav, func(p navProject) bool { return p.ID == project.ID })
	if i < 0 {
		v.Nav = append(v.Nav, navProject{ID: project.ID, Name: project.Name, IsActive: true})
		i = len(v.Nav) - 1
	}
	v.Nav[i].Pages = pages
}

// HasActiveProject reports whether one of the listed projects is open.
func (v baseView) HasActiveProject() bool {
	return slices.ContainsFunc(v.Nav, func(p navProject) bool { return p.IsActive })
}

// maxNavProjects caps the sidebar's project list; the Projects page lists all.
const maxNavProjects = 8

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

	signIn := h.signIn()
	authEnabled := signIn != nil
	isAuthenticated := signIn == nil || signIn.IsAuthenticated(r)

	view := baseView{
		PageTitle:       pageTitle,
		AssetVersion:    h.assetVersion,
		ActivePath:      activePath,
		CurrentPath:     r.URL.Path,
		Theme:           mode.Code(),
		T:               i18n.Get(lang),
		AuthEnabled:     authEnabled,
		IsAuthenticated: isAuthenticated,
		Nav:             make([]navProject, 0),
	}
	view.Notice = takeNotice(w, r, view.T.Tracker)
	if isAuthenticated {
		h.fillSidebar(r, &view)
	}
	return view
}

// fillSidebar adds the user's name and active projects to view. The sidebar
// is secondary: a failed lookup is logged and leaves it empty rather than
// failing the page.
func (h *Handler) fillSidebar(r *http.Request, view *baseView) {
	if h.tracker == nil {
		return
	}
	actor := tracker.Actor{UserKey: tracker.LocalUserKey}
	if signIn := h.signIn(); signIn != nil {
		userKey, ok := signIn.UserKey(r)
		if !ok {
			return
		}
		actor.UserKey = userKey
	}

	ctx := r.Context()
	view.UserName = view.T.Tracker.LocalUser
	if actor.UserKey != tracker.LocalUserKey {
		user, err := h.tracker.User(ctx, actor)
		if err != nil {
			h.logger.WarnContext(ctx, "sidebar user lookup failed", "err", err)
		}
		view.UserName = cmp.Or(user.Name, user.Email)
	}
	view.UserInitials = initials(view.UserName)

	projects, err := h.tracker.Projects(ctx, actor)
	if err != nil {
		h.logger.WarnContext(ctx, "sidebar project lookup failed", "err", err)
		return
	}
	for _, p := range projects {
		if p.IsArchived() {
			continue
		}
		if len(view.Nav) == maxNavProjects {
			break
		}
		path := projectPath(p.ID)
		view.Nav = append(view.Nav, navProject{
			ID:       p.ID,
			Name:     p.Name,
			IsActive: r.URL.Path == path || strings.HasPrefix(r.URL.Path, path+"/"),
		})
	}
}

// initials returns up to two capital letters from the first two words of
// name, or "?" when it has none.
func initials(name string) string {
	var b strings.Builder
	words := 0
	for word := range strings.FieldsSeq(name) {
		r, _ := utf8.DecodeRuneInString(word)
		b.WriteString(strings.ToUpper(string(r)))
		words++
		if words == 2 {
			break
		}
	}
	return cmp.Or(b.String(), "?")
}

// signIn returns the active sign-in, or nil when sign-in is off.
func (h *Handler) signIn() signInState {
	if h.accounts != nil {
		return h.accounts
	}
	if h.auth != nil && h.auth.IsEnabled() {
		return h.auth
	}
	return nil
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

// displayFuncs returns the template functions that print times for people.
// Stored times are UTC and the container clock is UTC, so without them pages
// would show times three hours behind Istanbul.
func displayFuncs(loc *time.Location) template.FuncMap {
	return template.FuncMap{
		"localTime": func(t time.Time) string { return t.In(loc).Format(displayTimeLayout) },
		"localDate": func(t time.Time) string { return t.In(loc).Format(displayDateLayout) },
		"longDate":  func(b i18n.Bundle, t time.Time) string { return b.Date(t.In(loc)) },
		"briefPart": newBriefPart,
	}
}
