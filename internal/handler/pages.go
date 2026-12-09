package handler

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/i18n"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

type homeView struct {
	baseView
}

type chatView struct {
	baseView
	ChatConfigured bool
	Prompt         string
	Reply          string
	ErrorMessage   string
}

type mailView struct {
	baseView
	MailConfigured bool
	FormName       string
	FormEmail      string
	FormSubject    string
	FormBody       string
	ErrorMessage   string
	SuccessMessage string
}

type componentRow struct {
	Key          string
	Label        string
	EnvPattern   string
	IsConfigured bool
}

type appView struct {
	baseView
	Components      []componentRow
	ConfiguredCount int
	TotalCount      int
	StoreKind       string
}

// readyTimeout bounds the dependency check inside /readyz, well under the
// platform probe timeout.
const readyTimeout = 800 * time.Millisecond

// Healthz responds 200 OK for container liveness probes.
func (h *Handler) Healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte(`{"status":"ok"}`)); err != nil {
		h.logger.ErrorContext(r.Context(), "writing healthz response failed", "err", err)
	}
}

// Readyz responds 200 OK for platform readiness probes, or 503 while a
// configured dependency (the tracker database) does not answer, so the
// platform stops routing traffic to a replica that cannot serve it.
func (h *Handler) Readyz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if h.ready != nil {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()
		if err := h.ready.Ping(ctx); err != nil {
			h.logger.WarnContext(r.Context(), "readiness check failed", "err", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			if _, writeErr := w.Write([]byte(`{"status":"unavailable"}`)); writeErr != nil {
				h.logger.ErrorContext(r.Context(), "writing readyz response failed", "err", writeErr)
			}
			return
		}
	}

	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte(`{"status":"ready"}`)); err != nil {
		h.logger.ErrorContext(r.Context(), "writing readyz response failed", "err", err)
	}
}

// Home renders the Faculty PCB Showcase landing page at "/".
func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	lang, _ := i18n.Resolve(r)
	bundle := i18n.Get(lang)
	base := h.resolveBaseView(w, r, "/", bundle.NavHome)

	h.render(w, r, http.StatusOK, "home.html", homeView{baseView: base})
}

// ChatGet renders the AI chat page at GET /chat.
func (h *Handler) ChatGet(w http.ResponseWriter, r *http.Request) {
	lang, _ := i18n.Resolve(r)
	bundle := i18n.Get(lang)
	base := h.resolveBaseView(w, r, "/chat", bundle.NavChat)

	isConfigured := h.chat != nil && h.chat.IsConfigured()
	h.render(w, r, http.StatusOK, "chat.html", chatView{
		baseView:       base,
		ChatConfigured: isConfigured,
	})
}

// ChatPost handles AI chat form submissions at POST /chat.
func (h *Handler) ChatPost(w http.ResponseWriter, r *http.Request) {
	lang, _ := i18n.Resolve(r)
	bundle := i18n.Get(lang)
	base := h.resolveBaseView(w, r, "/chat", bundle.NavChat)

	isConfigured := h.chat != nil && h.chat.IsConfigured()
	if !isConfigured {
		h.render(w, r, http.StatusServiceUnavailable, "chat.html", chatView{
			baseView:       base,
			ChatConfigured: false,
		})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)
	if err := r.ParseForm(); err != nil {
		h.render(w, r, http.StatusBadRequest, "chat.html", chatView{
			baseView:       base,
			ChatConfigured: true,
			ErrorMessage:   bundle.ChatValidationErr,
		})
		return
	}

	prompt := r.FormValue("prompt")
	reply, err := h.chat.Ask(r.Context(), prompt)
	if err != nil {
		status := http.StatusBadGateway
		errMsg := bundle.ChatServiceErr
		switch {
		case errors.Is(err, service.ErrChatNotConfigured):
			h.render(w, r, http.StatusServiceUnavailable, "chat.html", chatView{
				baseView:       base,
				ChatConfigured: false,
			})
			return
		case errors.Is(err, service.ErrInvalidPrompt):
			status = http.StatusBadRequest
			errMsg = bundle.ChatValidationErr
		default:
			h.logger.ErrorContext(r.Context(), "chat request failed", "err", err)
		}

		h.render(w, r, status, "chat.html", chatView{
			baseView:       base,
			ChatConfigured: true,
			Prompt:         prompt,
			ErrorMessage:   errMsg,
		})
		return
	}

	h.render(w, r, http.StatusOK, "chat.html", chatView{
		baseView:       base,
		ChatConfigured: true,
		Prompt:         prompt,
		Reply:          reply,
	})
}

// MailGet renders the contact form page at GET /mail.
func (h *Handler) MailGet(w http.ResponseWriter, r *http.Request) {
	lang, _ := i18n.Resolve(r)
	bundle := i18n.Get(lang)
	base := h.resolveBaseView(w, r, "/mail", bundle.NavMail)

	isConfigured := h.mail != nil && h.mail.IsConfigured()
	h.render(w, r, http.StatusOK, "mail.html", mailView{
		baseView:       base,
		MailConfigured: isConfigured,
	})
}

// MailPost handles contact form submissions at POST /mail.
func (h *Handler) MailPost(w http.ResponseWriter, r *http.Request) {
	lang, _ := i18n.Resolve(r)
	bundle := i18n.Get(lang)
	base := h.resolveBaseView(w, r, "/mail", bundle.NavMail)

	isConfigured := h.mail != nil && h.mail.IsConfigured()
	if !isConfigured {
		h.render(w, r, http.StatusServiceUnavailable, "mail.html", mailView{
			baseView:       base,
			MailConfigured: false,
		})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)
	if err := r.ParseForm(); err != nil {
		h.render(w, r, http.StatusBadRequest, "mail.html", mailView{
			baseView:       base,
			MailConfigured: true,
			ErrorMessage:   bundle.MailValidationErr,
		})
		return
	}

	msg := service.MailMessage{
		Name:    r.FormValue("name"),
		Email:   r.FormValue("email"),
		Subject: r.FormValue("subject"),
		Body:    r.FormValue("body"),
	}

	if err := h.mail.Send(r.Context(), msg); err != nil {
		status := http.StatusBadGateway
		errMsg := bundle.MailServiceErr
		switch {
		case errors.Is(err, service.ErrMailNotConfigured):
			h.render(w, r, http.StatusServiceUnavailable, "mail.html", mailView{
				baseView:       base,
				MailConfigured: false,
			})
			return
		case errors.Is(err, service.ErrInvalidMailInput):
			status = http.StatusBadRequest
			errMsg = bundle.MailValidationErr
		default:
			h.logger.ErrorContext(r.Context(), "mail send failed", "err", err)
		}

		h.render(w, r, status, "mail.html", mailView{
			baseView:       base,
			MailConfigured: true,
			FormName:       msg.Name,
			FormEmail:      msg.Email,
			FormSubject:    msg.Subject,
			FormBody:       msg.Body,
			ErrorMessage:   errMsg,
		})
		return
	}

	h.render(w, r, http.StatusOK, "mail.html", mailView{
		baseView:       base,
		MailConfigured: true,
		SuccessMessage: bundle.MailSentSuccess,
	})
}

// App renders the linked components control panel at GET /app using env var
// presence only (zero secret values).
func (h *Handler) App(w http.ResponseWriter, r *http.Request) {
	lang, _ := i18n.Resolve(r)
	bundle := i18n.Get(lang)
	base := h.resolveBaseView(w, r, "/app", bundle.NavApp)

	rows := make([]componentRow, 0, len(h.components))
	configured := 0
	for _, comp := range h.components {
		label := cmp.Or(bundle.ComponentLabels[comp.Key], comp.Key)
		if comp.IsConfigured {
			configured++
		}
		rows = append(rows, componentRow{
			Key:          comp.Key,
			Label:        label,
			EnvPattern:   comp.EnvPattern,
			IsConfigured: comp.IsConfigured,
		})
	}

	h.render(w, r, http.StatusOK, "app.html", appView{
		baseView:        base,
		Components:      rows,
		ConfiguredCount: configured,
		TotalCount:      len(rows),
		StoreKind:       h.storeKind,
	})
}

// Login shows the built-in sign-in form when accounts are on, sends the
// browser to the VibeHub login page when SSO is on, and otherwise redirects
// cleanly to "/".
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if h.accounts != nil {
		h.loginPage(w, r)
		return
	}
	if h.auth == nil || !h.auth.IsEnabled() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	next := service.SanitizeNext(r.URL.Query().Get("next"))
	// security: the redirect host comes from operator-set VK_AUTH_URL, never the
	// request; "next" is reduced to an allowlisted page route by SanitizeNext.
	http.Redirect(w, r, h.auth.LoginURL(r, next), http.StatusFound) //nolint:gosec // G710: target host is server config, next is an allowlisted route
}

// AuthCallback completes a VibeHub login: it exchanges the one-time ?code= for
// a signed session cookie, then redirects to the saved page route so the code
// never stays in the address bar or history. A rejected code (reused or
// expired) restarts the login; proxy outages answer 502 without detail.
func (h *Handler) AuthCallback(w http.ResponseWriter, r *http.Request) {
	if h.auth == nil || !h.auth.IsEnabled() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	query := r.URL.Query()
	next := service.SanitizeNext(query.Get("next"))

	identity, err := h.auth.CompleteLogin(r.Context(), w, r, query.Get("code"))
	switch {
	case err == nil:
		h.recordLogin(r, identity)
		// security: SanitizeNext returns a constant page route from a fixed list.
		http.Redirect(w, r, next, http.StatusFound) //nolint:gosec // G710: next is a constant from the SanitizeNext allowlist
	case errors.Is(err, service.ErrLoginRejected):
		h.logger.WarnContext(r.Context(), "sso login rejected", "err", err)
		retry := url.Values{}
		retry.Set("next", next)
		http.Redirect(w, r, "/login?"+retry.Encode(), http.StatusFound)
	default:
		h.logger.ErrorContext(r.Context(), "sso code exchange failed", "err", err)
		http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
	}
}

// Logout ends the built-in session (POST only), or clears the app session
// and ends the VibeHub SSO session too when SSO is on. Either way the browser
// returns to the home page.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if h.accounts != nil {
		h.logOutAccount(w, r)
		return
	}
	if h.auth == nil || !h.auth.IsEnabled() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	h.auth.ClearSession(w, r)
	// security: the redirect host comes from operator-set VK_AUTH_URL; return_to
	// is the app's own origin.
	http.Redirect(w, r, h.auth.LogoutURL(r), http.StatusSeeOther) //nolint:gosec // G710: target host is server config
}

// recordLogin stores the signed-in user for the tracker's member lookup. A
// failure is logged and does not block the login: the user row is created
// bare when they first create a project, and refreshed at the next login.
func (h *Handler) recordLogin(r *http.Request, identity service.Identity) {
	if h.tracker == nil {
		return
	}
	err := h.tracker.RecordLogin(r.Context(), tracker.User{
		Key:   identity.UserKey,
		Email: identity.Email,
		Name:  identity.Name,
	})
	if err != nil {
		h.logger.ErrorContext(r.Context(), "recording login failed", "err", err)
	}
}
