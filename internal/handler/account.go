package handler

import (
	"errors"
	"net/http"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/account"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/i18n"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
)

// afterSignUp is where a new account lands: the tracker, where they can
// create a project or wait to be added to one.
const afterSignUp = "/tracker"

type accountView struct {
	baseView
	// Next is the allowlisted page to open after signing in.
	Next         string
	Name         string
	Email        string
	ErrorMessage string
}

// LoginPost checks the built-in sign-in form and, on success, sends the
// browser to the allowlisted page it came from. Failures re-render the form
// with one message that never says whether the email has an account. It
// answers 404 unless built-in accounts are on.
func (h *Handler) LoginPost(w http.ResponseWriter, r *http.Request) {
	if h.accounts == nil {
		http.NotFound(w, r)
		return
	}
	if !parseAccountForm(w, r) {
		return
	}

	next := service.SanitizeNext(r.PostForm.Get("next"))
	email := r.PostForm.Get("email")
	err := h.accounts.LogIn(w, r, email, r.PostForm.Get("password"))
	if err == nil {
		// security: SanitizeNext returns a constant page route from a fixed list.
		http.Redirect(w, r, next, http.StatusSeeOther) //nolint:gosec // G710: next is a constant from the SanitizeNext allowlist
		return
	}

	base := h.resolveBaseView(w, r, "/login", "")
	text := base.T.Account
	base.PageTitle = text.LoginTitle
	view := accountView{baseView: base, Next: next, Email: email}

	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, account.ErrInvalidCredentials):
		status, view.ErrorMessage = http.StatusUnauthorized, text.ErrInvalid
	case errors.Is(err, account.ErrTooManyAttempts):
		h.logger.WarnContext(r.Context(), "sign-in locked after repeated failures")
		status, view.ErrorMessage = http.StatusTooManyRequests, text.ErrLocked
	default:
		h.logger.ErrorContext(r.Context(), "sign-in failed", "err", err)
		view.ErrorMessage = text.ErrService
	}
	h.render(w, r, status, "login.html", view)
}

// SignupGet shows the built-in sign-up form. A signed-in visitor goes to the
// tracker instead. It answers 404 unless built-in accounts are on.
func (h *Handler) SignupGet(w http.ResponseWriter, r *http.Request) {
	if h.accounts == nil {
		http.NotFound(w, r)
		return
	}
	if h.accounts.IsAuthenticated(r) {
		http.Redirect(w, r, afterSignUp, http.StatusSeeOther)
		return
	}

	base := h.resolveBaseView(w, r, "/signup", "")
	base.PageTitle = base.T.Account.SignupTitle
	h.render(w, r, http.StatusOK, "signup.html", accountView{baseView: base})
}

// SignupPost creates an account from the sign-up form, signs the browser in
// and opens the tracker. Invalid input re-renders the form with the field's
// message; it answers 404 unless built-in accounts are on.
func (h *Handler) SignupPost(w http.ResponseWriter, r *http.Request) {
	if h.accounts == nil {
		http.NotFound(w, r)
		return
	}
	if !parseAccountForm(w, r) {
		return
	}

	in := account.SignUpInput{
		Name:     r.PostForm.Get("name"),
		Email:    r.PostForm.Get("email"),
		Password: r.PostForm.Get("password"),
	}
	err := h.accounts.SignUp(w, r, in)
	if err == nil {
		http.Redirect(w, r, afterSignUp, http.StatusSeeOther)
		return
	}

	base := h.resolveBaseView(w, r, "/signup", "")
	text := base.T.Account
	base.PageTitle = text.SignupTitle
	view := accountView{baseView: base, Name: in.Name, Email: in.Email}

	status := http.StatusInternalServerError
	if verr, ok := errors.AsType[*account.ValidationError](err); ok {
		status, view.ErrorMessage = http.StatusBadRequest, signUpMessage(text, verr)
	} else if errors.Is(err, account.ErrEmailTaken) {
		status, view.ErrorMessage = http.StatusConflict, text.ErrEmailTaken
	} else {
		h.logger.ErrorContext(r.Context(), "sign-up failed", "err", err)
		view.ErrorMessage = text.ErrService
	}
	h.render(w, r, status, "signup.html", view)
}

// loginPage shows the built-in sign-in form, or sends an already signed-in
// visitor straight on to the allowlisted next page.
func (h *Handler) loginPage(w http.ResponseWriter, r *http.Request) {
	next := service.SanitizeNext(r.URL.Query().Get("next"))
	if h.accounts.IsAuthenticated(r) {
		// security: SanitizeNext returns a constant page route from a fixed list.
		http.Redirect(w, r, next, http.StatusSeeOther) //nolint:gosec // G710: next is a constant from the SanitizeNext allowlist
		return
	}

	base := h.resolveBaseView(w, r, "/login", "")
	base.PageTitle = base.T.Account.LoginTitle
	h.render(w, r, http.StatusOK, "login.html", accountView{baseView: base, Next: next})
}

// logOutAccount ends a built-in session. Only POST signs out: a GET could be
// triggered by any other site, so it just returns to the home page.
func (h *Handler) logOutAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		if err := h.accounts.LogOut(w, r); err != nil {
			h.logger.ErrorContext(r.Context(), "sign-out failed", "err", err)
		}
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// parseAccountForm parses a size-limited form body, answering 400 itself
// when the body is unreadable.
func parseAccountForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return false
	}
	return true
}

func signUpMessage(text i18n.AccountText, verr *account.ValidationError) string {
	switch verr.Field {
	case "name":
		if verr.Reason == account.ReasonTooLong {
			return text.ErrNameTooLong
		}
		return text.ErrNameRequired
	case "password":
		if verr.Reason == account.ReasonTooLong {
			return text.ErrPasswordLong
		}
		return text.ErrPasswordShort
	default:
		return text.ErrEmailInvalid
	}
}
