// Package i18n resolves request language preferences (Turkish by default,
// English optional via query parameter or cookie) and supplies localized UI
// copy for CEE Tracker.
package i18n

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	// CookieName is the HTTP cookie key used to persist language preference.
	CookieName = "lang"
	// QueryParam is the URL query parameter used to switch languages.
	QueryParam = "lang"
)

// Lang identifies a supported interface language. Zero is LangUnknown so an
// uninitialized value is never silently treated as a selected language.
type Lang int

const (
	// LangUnknown represents an unset or unrecognized language value.
	LangUnknown Lang = iota
	// LangTR represents Turkish (the default site language).
	LangTR
	// LangEN represents English.
	LangEN
)

// Code returns the lowercase BCP-47 language code ("tr" or "en").
func (l Lang) Code() string {
	switch l {
	case LangEN:
		return "en"
	default:
		return "tr"
	}
}

// Parse converts a language code string into a Lang value. Unknown values
// return LangUnknown.
func Parse(raw string) Lang {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "tr":
		return LangTR
	case "en":
		return LangEN
	default:
		return LangUnknown
	}
}

// Resolve determines the active language from the request's query parameter
// first, then its language cookie, defaulting to Turkish (LangTR). The boolean
// reports whether the language came explicitly from the query parameter so the
// caller can persist it in a cookie.
func Resolve(r *http.Request) (Lang, bool) {
	if q := Parse(r.URL.Query().Get(QueryParam)); q != LangUnknown {
		return q, true
	}

	if cookie, err := r.Cookie(CookieName); err == nil {
		if c := Parse(cookie.Value); c != LangUnknown {
			return c, false
		}
	}

	return LangTR, false
}

// SetCookie persists the selected language in a SameSite=Lax HTTP cookie.
func SetCookie(w http.ResponseWriter, r *http.Request, lang Lang) {
	isSecure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	// security: a non-sensitive preference; Secure follows the request scheme
	// so plain-HTTP local runs still persist it.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure is set whenever the request is HTTPS
		Name:     CookieName,
		Value:    lang.Code(),
		Path:     "/",
		MaxAge:   60 * 60 * 24 * 30,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecure,
	})
}

// Bundle contains localized UI strings for a single language. Templates read
// every user-visible label from a Bundle so no Turkish or English copy is
// hard-coded in HTML or JavaScript.
type Bundle struct {
	LangCode          string
	MonthNames        [12]string
	SkipLink          string
	MenuLabel         string
	MenuClose         string
	LangLabel         string
	ThemeLabel        string
	ThemeToDark       string
	ThemeToLight      string
	BreadcrumbLabel   string
	SiteTitle         string
	SiteDescription   string
	NavHome           string
	NavChat           string
	NavMail           string
	NavApp            string
	NavTracker        string
	SideProjects      string
	SideAllProjects   string
	SideMore          string
	FooterLine        string
	NavLogin          string
	NavLogout         string
	FormSending       string
	ChatTitle         string
	ChatSubtitle      string
	ChatNotConfigured string
	ChatPromptLabel   string
	ChatPromptHint    string
	ChatSubmit        string
	ChatReplyHeading  string
	ChatValidationErr string
	ChatServiceErr    string
	ChatEmptyTitle    string
	ChatEmptyBody     string
	ChatSuggestLabel  string
	ChatSuggestions   []string
	ChatYouLabel      string
	ChatBotLabel      string
	ChatShortcutHint  string
	MailTitle         string
	MailSubtitle      string
	MailDisabled      string
	MailNameLabel     string
	MailEmailLabel    string
	MailSubjectLabel  string
	MailMessageLabel  string
	MailSubmit        string
	MailSentSuccess   string
	MailValidationErr string
	MailServiceErr    string
	MailEmailHint     string
	MailAsideTitle    string
	MailAsidePoints   []string
	AppTitle          string
	AppSubtitle       string
	AppSecurityNote   string
	AppColComponent   string
	AppColEnvVar      string
	AppColStatus      string
	StatusConfigured  string
	StatusNotSet      string
	AppSumConfigured  string
	AppSumExposed     string
	AppSumExposedNote string
	AppSumMode        string
	AppSumModeValue   string
	ComponentLabels   map[string]string
	Tracker           TrackerText
	Dashboard         DashboardText
	Account           AccountText
}

// Date writes a day the way people read it, for example "13 December 2026".
func (b Bundle) Date(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), b.MonthNames[t.Month()-1], t.Year())
}

// DateTime writes a day as Date does, followed by the time, for example
// "13 December 2026, 15:04".
func (b Bundle) DateTime(t time.Time) string {
	return b.Date(t) + ", " + t.Format("15:04")
}

// Get returns the translation bundle for the requested language, defaulting to
// Turkish when lang is LangUnknown.
func Get(lang Lang) Bundle {
	if lang == LangEN {
		return englishBundle()
	}
	return turkishBundle()
}

func turkishBundle() Bundle {
	return Bundle{
		LangCode: "tr",
		MonthNames: [12]string{
			"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran",
			"Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık",
		},
		SkipLink:          "Ana içeriğe geç",
		MenuLabel:         "Menü",
		MenuClose:         "Menüyü kapat",
		LangLabel:         "Dil seçimi",
		ThemeLabel:        "Tema",
		ThemeToDark:       "Koyu temaya geç",
		ThemeToLight:      "Açık temaya geç",
		BreadcrumbLabel:   "Sayfa konumu",
		SiteTitle:         "CEE Tracker",
		SiteDescription:   "Gereksinimleri, sprintleri ve testleri tek yerde izleyin; bir gereksinimin durumu test sonuçlarıyla kanıtlanır.",
		NavHome:           "Ana sayfa",
		NavChat:           "AI asistan",
		NavMail:           "İletişim",
		NavApp:            "Sistem durumu",
		NavTracker:        "Projeler",
		SideProjects:      "Projeleriniz",
		SideAllProjects:   "Tüm projeler",
		SideMore:          "Diğer",
		FooterLine:        "CEE Tracker, Go ve PostgreSQL ile yazıldı",
		NavLogin:          "Giriş",
		NavLogout:         "Çıkış",
		FormSending:       "Gönderiliyor…",
		ChatTitle:         "AI asistan",
		ChatSubtitle:      "Gereksinim, kabul ölçütü ve test adımı yazarken yardım alın. VK_LLM_* tanımlandığında çalışır.",
		ChatNotConfigured: "AI not configured",
		ChatPromptLabel:   "Mesajınız",
		ChatPromptHint:    "Örnek: Giriş sayfası için kabul ölçütleri yaz.",
		ChatSubmit:        "Gönder",
		ChatReplyHeading:  "Asistan Yanıtı",
		ChatValidationErr: "Lütfen boş olmayan bir mesaj girin.",
		ChatServiceErr:    "AI servisine şu anda ulaşılamıyor. Lütfen daha sonra tekrar deneyin.",
		ChatEmptyTitle:    "Bir soruyla başlayın",
		ChatEmptyBody:     "Gereksinimler, testler veya yazılım kalitesi hakkında sorun.",
		ChatSuggestLabel:  "Ya da önerilen bir soruyu seçin:",
		ChatSuggestions: []string{
			"Şifre sıfırlama için bir gereksinim yaz.",
			"Bu gereksinim için test adımları öner: kullanıcı e-postayla giriş yapar.",
			"İyi bir kabul ölçütü nasıl olur?",
		},
		ChatYouLabel:      "Siz",
		ChatBotLabel:      "Asistan",
		ChatShortcutHint:  "Göndermek için Ctrl + Enter",
		MailTitle:         "İletişim",
		MailSubtitle:      "Soru veya geri bildiriminizi gönderin. VibeHub e-posta servisi bağlıyken çalışır.",
		MailDisabled:      "İletişim formu şu anda devre dışı (VK_MAIL_* veya CONTACT_EMAIL yapılandırılmamış).",
		MailNameLabel:     "Ad Soyad",
		MailEmailLabel:    "E-posta Adresi",
		MailSubjectLabel:  "Konu",
		MailMessageLabel:  "Mesaj",
		MailSubmit:        "Mesaj Gönder",
		MailSentSuccess:   "Mesajınız başarıyla iletildi.",
		MailValidationErr: "Lütfen tüm alanları geçerli bilgilerle doldurun.",
		MailServiceErr:    "Mesaj şu anda gönderilemedi. Lütfen daha sonra tekrar deneyin.",
		MailEmailHint:     "Biçim: ad@ornek.edu.tr",
		MailAsideTitle:    "Mesajınıza ne olur?",
		MailAsidePoints: []string{
			"Form yalnızca VibeHub e-posta servisi üzerinden proje iletişim adresine iletilir.",
			"Girdiler sunucu tarafında uzunluk ve biçim için doğrulanır.",
			"Kişisel verileriniz kayıt dosyalarına yazılmaz.",
		},
		AppTitle:          "Sistem durumu",
		AppSubtitle:       "VibeHub ortam değişkeni varlığına göre algılanan platform bileşenleri.",
		AppSecurityNote:   "Güvenlik kuralı: Bu panel yalnızca ortam değişkenlerinin tanımlı olup olmadığını gösterir; gizli anahtar veya bağlantı değerleri asla görüntülenmez.",
		AppColComponent:   "Bileşen",
		AppColEnvVar:      "Ortam Değişkeni",
		AppColStatus:      "Durum",
		StatusConfigured:  "Yapılandırıldı",
		StatusNotSet:      "Yapılandırılmadı",
		AppSumConfigured:  "Yapılandırılan bileşen",
		AppSumExposed:     "Görüntülenen gizli değer",
		AppSumExposedNote: "Değerler değil, yalnızca durum gösterilir",
		AppSumMode:        "Algılama yöntemi",
		AppSumModeValue:   "Yalnızca varlık",
		ComponentLabels: map[string]string{
			"database": "Veritabanı",
			"redis":    "Redis Önbellek",
			"rustfs":   "RustFS Nesne Depolama",
			"llm":      "AI / LLM Servisi",
			"mail":     "E-posta Servisi",
			"auth":     "Oturum açma",
		},
		Tracker:   turkishTracker(),
		Dashboard: turkishDashboard(),
		Account:   turkishAccount(),
	}
}

func englishBundle() Bundle {
	return Bundle{
		LangCode: "en",
		MonthNames: [12]string{
			"January", "February", "March", "April", "May", "June",
			"July", "August", "September", "October", "November", "December",
		},
		SkipLink:          "Skip to main content",
		MenuLabel:         "Menu",
		MenuClose:         "Close menu",
		LangLabel:         "Language",
		ThemeLabel:        "Theme",
		ThemeToDark:       "Switch to dark mode",
		ThemeToLight:      "Switch to light mode",
		BreadcrumbLabel:   "Breadcrumb",
		SiteTitle:         "CEE Tracker",
		SiteDescription:   "Track requirements, sprints and tests in one place; a requirement's status is proven by its test results.",
		NavHome:           "Home",
		NavChat:           "AI assistant",
		NavMail:           "Contact",
		NavApp:            "System status",
		NavTracker:        "Projects",
		SideProjects:      "Your projects",
		SideAllProjects:   "All projects",
		SideMore:          "More",
		FooterLine:        "CEE Tracker, written in Go with PostgreSQL",
		NavLogin:          "Login",
		NavLogout:         "Logout",
		FormSending:       "Sending…",
		ChatTitle:         "AI assistant",
		ChatSubtitle:      "Get help writing requirements, acceptance criteria and test steps. Works when VK_LLM_* is set.",
		ChatNotConfigured: "AI not configured",
		ChatPromptLabel:   "Your message",
		ChatPromptHint:    "Example: Write acceptance criteria for the sign-in page.",
		ChatSubmit:        "Send",
		ChatReplyHeading:  "Assistant Reply",
		ChatValidationErr: "Please enter a non-empty message.",
		ChatServiceErr:    "The AI service is currently unavailable. Please try again later.",
		ChatEmptyTitle:    "Start with a question",
		ChatEmptyBody:     "Ask about requirements, tests or software quality.",
		ChatSuggestLabel:  "Or pick a suggested question:",
		ChatSuggestions: []string{
			"Write a requirement for password reset.",
			"Suggest test steps for: a user signs in with email.",
			"What makes a good acceptance criterion?",
		},
		ChatYouLabel:      "You",
		ChatBotLabel:      "Assistant",
		ChatShortcutHint:  "Press Ctrl + Enter to send",
		MailTitle:         "Contact",
		MailSubtitle:      "Send a question or feedback. Works when the VibeHub mail gateway is linked.",
		MailDisabled:      "Contact form is currently disabled (VK_MAIL_* or CONTACT_EMAIL not configured).",
		MailNameLabel:     "Full Name",
		MailEmailLabel:    "Email Address",
		MailSubjectLabel:  "Subject",
		MailMessageLabel:  "Message",
		MailSubmit:        "Send Message",
		MailSentSuccess:   "Your message has been sent.",
		MailValidationErr: "Please complete all fields with valid information.",
		MailServiceErr:    "Unable to send message right now. Please try again later.",
		MailEmailHint:     "Format: name@example.edu",
		MailAsideTitle:    "What happens to your message?",
		MailAsidePoints: []string{
			"The form goes only to the project contact address, through the VibeHub mail gateway.",
			"Inputs are validated server-side for length and format.",
			"Your personal data is never written to logs.",
		},
		AppTitle:          "System status",
		AppSubtitle:       "Platform components detected solely by VibeHub environment variable presence.",
		AppSecurityNote:   "Security rule: This panel reports presence only. Secret values, credentials, and tokens are never displayed.",
		AppColComponent:   "Component",
		AppColEnvVar:      "Environment Variable",
		AppColStatus:      "Status",
		StatusConfigured:  "Configured",
		StatusNotSet:      "Not configured",
		AppSumConfigured:  "Components configured",
		AppSumExposed:     "Secret values displayed",
		AppSumExposedNote: "Status is shown, never values",
		AppSumMode:        "Detection mode",
		AppSumModeValue:   "Presence only",
		ComponentLabels: map[string]string{
			"database": "Database",
			"redis":    "Redis Cache",
			"rustfs":   "RustFS Object Storage",
			"llm":      "AI / LLM Backend",
			"mail":     "Mail Gateway",
			"auth":     "Sign-in",
		},
		Tracker:   englishTracker(),
		Dashboard: englishDashboard(),
		Account:   englishAccount(),
	}
}
