// Package handler implements HTTP page and health probe handlers for the
// Faculty PCB Showcase web application.
package handler

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/i18n"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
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

// AuthFlow builds SSO login redirects and clears local session cookies.
type AuthFlow interface {
	LoginURL(next string) string
	ClearSession(w http.ResponseWriter, r *http.Request)
}

// AuthProvider composes SSO state and login/logout flow operations.
type AuthProvider interface {
	AuthState
	AuthFlow
}

// Compile-time assertions guaranteeing service types satisfy consumer interfaces.
var (
	_ ChatClient   = (*service.ChatService)(nil)
	_ MailSender   = (*service.MailService)(nil)
	_ AuthProvider = (*service.AuthService)(nil)
)

// Deps groups dependencies required to construct a Handler.
type Deps struct {
	Assets     fs.FS
	Components []config.Component
	Chat       ChatClient
	Mail       MailSender
	Auth       AuthProvider
	Logger     *slog.Logger
}

// Handler serves HTML pages, form actions, SSO routes, and health probes.
type Handler struct {
	templates  map[string]*template.Template
	components []config.Component
	chat       ChatClient
	mail       MailSender
	auth       AuthProvider
	logger     *slog.Logger
}

// New compiles page templates from the supplied filesystem and returns a ready
// Handler. It returns an error if any template fails to parse.
func New(deps Deps) (*Handler, error) {
	pages := []string{
		"home.html",
		"chat.html",
		"mail.html",
		"app.html",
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

	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	components := make([]config.Component, len(deps.Components))
	copy(components, deps.Components)

	return &Handler{
		templates:  compiled,
		components: components,
		chat:       deps.Chat,
		mail:       deps.Mail,
		auth:       deps.Auth,
		logger:     logger,
	}, nil
}

type baseView struct {
	PageTitle       string
	ActivePath      string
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

	authEnabled := h.auth != nil && h.auth.IsEnabled()
	isAuthenticated := h.auth == nil || h.auth.IsAuthenticated(r)

	return baseView{
		PageTitle:       pageTitle,
		ActivePath:      activePath,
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
