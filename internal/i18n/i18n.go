// Package i18n resolves request language preferences (Turkish by default,
// English optional via query parameter or cookie) and supplies localized UI
// copy for the Faculty PCB Showcase site.
package i18n

import (
	"net/http"
	"strings"
)

const (
	// CookieName is the HTTP cookie key used to persist language preference.
	CookieName = "lang"
	// QueryParam is the URL query parameter used to switch languages.
	QueryParam = "lang"

	// DisclaimerText is the required unofficial student showcase notice shown
	// in every page footer.
	DisclaimerText = "Unofficial student demo. Not affiliated with Istanbul Okan University."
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
	SkipLink          string
	MenuLabel         string
	LangLabel         string
	ThemeLabel        string
	ThemeToDark       string
	ThemeToLight      string
	BreadcrumbLabel   string
	SiteTitle         string
	UniversityName    string
	DepartmentName    string
	FacultyStrip      string
	NavHome           string
	NavChat           string
	NavMail           string
	NavApp            string
	NavTracker        string
	NavResearch       string
	NavLabs           string
	NavCurriculum     string
	NavLogin          string
	NavLogout         string
	HeroKicker        string
	HeroTitle         string
	HeroSubtitle      string
	HeroPrimaryCTA    string
	HeroSecondaryCTA  string
	HeroStats         []Stat
	HeroImageAlt      string
	ConsoleTitle      string
	ConsoleBadge      string
	ConsolePause      string
	ConsoleResume     string
	ConsoleLines      []string
	IntroHeading      string
	IntroLead         string
	IntroParagraph    string
	Pillars           []Pillar
	FeaturesHeading   string
	FeaturesLead      string
	FeatureOpen       string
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
	FooterTagline     string
	FooterNavHeading  string
	FooterStackTitle  string
	FooterStack       []string
	FooterDisclaimer  string
	FooterNoteTR      string
	Tracker           TrackerText
	Account           AccountText
}

// Pillar describes one highlight card in the landing page department intro.
type Pillar struct {
	Code  string
	Title string
	Body  string
}

// Stat is a short headline figure shown in the landing page hero, such as
// "0" with the label "external CDN requests".
type Stat struct {
	Value string
	Label string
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
		LangCode:         "tr",
		SkipLink:         "Ana içeriğe geç",
		MenuLabel:        "Menü",
		LangLabel:        "Dil seçimi",
		ThemeLabel:       "Tema",
		ThemeToDark:      "Koyu temaya geç",
		ThemeToLight:     "Açık temaya geç",
		BreadcrumbLabel:  "Sayfa konumu",
		SiteTitle:        "İstanbul Okan Üniversitesi Bilgisayar Mühendisliği — Öğrenci Vitrin Projesi",
		UniversityName:   "İSTANBUL OKAN ÜNİVERSİTESİ",
		DepartmentName:   "Bilgisayar Mühendisliği Bölümü",
		FacultyStrip:     "MÜHENDİSLİK VE DOĞA BİLİMLERİ FAKÜLTESİ · BİLGİSAYAR MÜHENDİSLİĞİ · FACULTY PCB SHOWCASE",
		NavHome:          "Ana Sayfa",
		NavChat:          "AI Sohbet",
		NavMail:          "İletişim",
		NavApp:           "Kontrol Paneli",
		NavTracker:       "Takip",
		NavResearch:      "Araştırma",
		NavLabs:          "Laboratuvarlar",
		NavCurriculum:    "Müfredat",
		NavLogin:         "Giriş",
		NavLogout:        "Çıkış",
		HeroKicker:       "CENG · DONANIMDAN BULUTA MÜHENDİSLİK",
		HeroTitle:        "Bilgisayar Mühendisliği Öğrenci Vitrin Platformu",
		HeroSubtitle:     "Gömülü sistemler, yazılım kalitesi, dağıtık mimariler ve yapay zeka odağında modern mühendislik pratiğini sergileyen durumsuz Go web uygulaması.",
		HeroPrimaryCTA:   "Kontrol Panelini Aç",
		HeroSecondaryCTA: "AI Sohbeti Dene",
		HeroStats: []Stat{
			{Value: "0", Label: "harici CDN isteği"},
			{Value: "TR · EN", Label: "iki dilli arayüz"},
			{Value: "20 sn", Label: "zarif kapanış süresi"},
		},
		HeroImageAlt:  "Bakır yolları ve merkezde CENG işlemcisi bulunan özgün baskı devre kartı çizimi",
		ConsoleTitle:  "ceng-pcb-telemetry // canlı durum akışı",
		ConsoleBadge:  "CANLI SİMÜLASYON",
		ConsolePause:  "Duraklat",
		ConsoleResume: "Devam Et",
		ConsoleLines: []string{
			"[00:01] SYS  boot okan-ceng/pcb-showcase go1.26 stateless=true",
			"[00:02] NET  http listener bound on :8080 (read-header-timeout=5s)",
			"[00:03] SEC  headers active: CSP=self X-Frame-Options=DENY",
			"[00:04] I18N locale catalog ready default=tr fallback=en",
			"[00:05] PROBE GET /healthz -> 200 OK · GET /readyz -> 200 OK",
			"[00:06] PCB  bus-0 clock=120MHz temp=38.4C crc=PASS",
			"[00:07] LAB  ceng413 quality-gate vet=PASS race-tests=PASS",
			"[00:08] SYNC standby — sıfır CDN, yerel Red Hat fontları yüklü",
		},
		IntroHeading:   "Bölüm Hakkında",
		IntroLead:      "İstanbul Okan Üniversitesi Bilgisayar Mühendisliği; sağlam teorik temeli uygulamalı sistem tasarımı ve endüstri standartlarıyla birleştirir.",
		IntroParagraph: "Bu gayriresmi öğrenci vitrin uygulaması; yüksek kaliteli yazılım mühendisliği, temiz katmanlı Go mimarisi, güvenli konteyner paketleme ve bulut-yerli gözlemlenebilirlik ilkelerini örneklemek amacıyla geliştirilmiştir.",
		Pillars: []Pillar{
			{
				Code:  "01 // SİSTEM",
				Title: "Donanım & Gömülü Sistemler",
				Body:  "Sayısal tasarım, mikroişlemci mimarileri ve gerçek zamanlı yazılım-donanım entegrasyonu.",
			},
			{
				Code:  "02 // YAZILIM",
				Title: "Yazılım Kalitesi & DevSecOps",
				Body:  "Durumsuz servisler, otomatik testler, güvenli kapsayıcılar ve sürekli doğrulama hatları.",
			},
			{
				Code:  "03 // ZEKA",
				Title: "Yapay Zeka & Veri Mühendisliği",
				Body:  "Makine öğrenmesi, büyük dil modelleri ve ölçeklenebilir veri işleme mimarileri.",
			},
		},
		FeaturesHeading:   "Platformu Keşfedin",
		FeaturesLead:      "Her modül ortam değişkenleriyle etkinleşir; yapılandırılmadığında güvenle devre dışı kalır.",
		FeatureOpen:       "Aç",
		FormSending:       "Gönderiliyor…",
		ChatTitle:         "Bölüm AI Sohbet Asistanı",
		ChatSubtitle:      "VK_LLM_* ortam değişkenleri tanımlandığında bölüm ve teknik sorular için yapay zeka yanıtları üretir.",
		ChatNotConfigured: "AI not configured",
		ChatPromptLabel:   "Mesajınız",
		ChatPromptHint:    "Örnek: Bilgisayar mühendisliği yazılım kalitesi ilkeleri nelerdir?",
		ChatSubmit:        "Gönder",
		ChatReplyHeading:  "Asistan Yanıtı",
		ChatValidationErr: "Lütfen boş olmayan bir mesaj girin.",
		ChatServiceErr:    "AI servisine şu anda ulaşılamıyor. Lütfen daha sonra tekrar deneyin.",
		ChatEmptyTitle:    "Bir soruyla başlayın",
		ChatEmptyBody:     "Bölüm, dersler veya yazılım mühendisliği hakkında sorun.",
		ChatSuggestLabel:  "Ya da önerilen bir soruyu seçin:",
		ChatSuggestions: []string{
			"Durumsuz bir Go web servisi nasıl tasarlanır?",
			"Yazılım kalitesi için hangi testler önemlidir?",
			"Gömülü sistemler dersinde neler öğrenilir?",
		},
		ChatYouLabel:      "Siz",
		ChatBotLabel:      "Asistan",
		ChatShortcutHint:  "Göndermek için Ctrl + Enter",
		MailTitle:         "İletişim Formu",
		MailSubtitle:      "VibeHub e-posta servisi bağlandığında mesajınızı bölüm iletişim adresine iletir.",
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
			"Form yalnızca VibeHub e-posta servisi üzerinden bölüm iletişim adresine iletilir.",
			"Girdiler sunucu tarafında uzunluk ve biçim için doğrulanır.",
			"Kişisel verileriniz kayıt dosyalarına yazılmaz.",
		},
		AppTitle:          "Bağlı Bileşenler Kontrol Paneli",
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
			"auth":     "SSO Kimlik Doğrulama",
		},
		FooterTagline:    "Yazılım kalitesi dersi kapsamında geliştirilen, durumsuz ve CDN'siz bir Go vitrin uygulaması.",
		FooterNavHeading: "Sayfalar",
		FooterStackTitle: "Teknoloji",
		FooterStack:      []string{"Go 1.26 standart kütüphane", "html/template + //go:embed", "VibeHub konteyner dağıtımı"},
		FooterDisclaimer: DisclaimerText,
		FooterNoteTR:     "Gayriresmi öğrenci demosu. İstanbul Okan Üniversitesi ile resmi bir bağı yoktur.",
		Tracker:          turkishTracker(),
		Account:          turkishAccount(),
	}
}

func englishBundle() Bundle {
	return Bundle{
		LangCode:         "en",
		SkipLink:         "Skip to main content",
		MenuLabel:        "Menu",
		LangLabel:        "Language",
		ThemeLabel:       "Theme",
		ThemeToDark:      "Switch to dark mode",
		ThemeToLight:     "Switch to light mode",
		BreadcrumbLabel:  "Breadcrumb",
		SiteTitle:        "Istanbul Okan University Computer Engineering — Student Showcase",
		UniversityName:   "ISTANBUL OKAN UNIVERSITY",
		DepartmentName:   "Computer Engineering Department",
		FacultyStrip:     "FACULTY OF ENGINEERING AND NATURAL SCIENCES · COMPUTER ENGINEERING · FACULTY PCB SHOWCASE",
		NavHome:          "Home",
		NavChat:          "AI Chat",
		NavMail:          "Contact",
		NavApp:           "Control Panel",
		NavTracker:       "Tracker",
		NavResearch:      "Research",
		NavLabs:          "Labs",
		NavCurriculum:    "Curriculum",
		NavLogin:         "Login",
		NavLogout:        "Logout",
		HeroKicker:       "CENG · ENGINEERING FROM SILICON TO CLOUD",
		HeroTitle:        "Computer Engineering Student Showcase",
		HeroSubtitle:     "A stateless Go standard-library web application demonstrating software quality, clean architecture, and cloud-native engineering practices.",
		HeroPrimaryCTA:   "Open Control Panel",
		HeroSecondaryCTA: "Try AI Chat",
		HeroStats: []Stat{
			{Value: "0", Label: "external CDN requests"},
			{Value: "TR · EN", Label: "bilingual interface"},
			{Value: "20 s", Label: "graceful shutdown budget"},
		},
		HeroImageAlt:  "Original printed circuit board illustration with copper traces and a central CENG processor",
		ConsoleTitle:  "ceng-pcb-telemetry // live status feed",
		ConsoleBadge:  "SIMULATED LIVE",
		ConsolePause:  "Pause",
		ConsoleResume: "Resume",
		ConsoleLines: []string{
			"[00:01] SYS  boot okan-ceng/pcb-showcase go1.26 stateless=true",
			"[00:02] NET  http listener bound on :8080 (read-header-timeout=5s)",
			"[00:03] SEC  headers active: CSP=self X-Frame-Options=DENY",
			"[00:04] I18N locale catalog ready default=tr active=en",
			"[00:05] PROBE GET /healthz -> 200 OK · GET /readyz -> 200 OK",
			"[00:06] PCB  bus-0 clock=120MHz temp=38.4C crc=PASS",
			"[00:07] LAB  ceng413 quality-gate vet=PASS race-tests=PASS",
			"[00:08] SYNC standby — zero CDN, self-hosted Red Hat fonts loaded",
		},
		IntroHeading:   "About the Department",
		IntroLead:      "Istanbul Okan University Computer Engineering combines foundational computer science with practical systems engineering and industry quality standards.",
		IntroParagraph: "This unofficial student demo showcases clean layered Go design, hardened non-root container packaging, strict zero-secret handling, and resilient cloud-native conventions.",
		Pillars: []Pillar{
			{
				Code:  "01 // SYSTEMS",
				Title: "Hardware & Embedded Systems",
				Body:  "Digital logic, computer architecture, PCB-level telemetry, and hardware-software co-design.",
			},
			{
				Code:  "02 // SOFTWARE",
				Title: "Software Quality & DevSecOps",
				Body:  "Stateless Go services, automated tests, hardened containers, and repeatable CI quality gates.",
			},
			{
				Code:  "03 // INTELLIGENCE",
				Title: "AI & Data Engineering",
				Body:  "Machine learning, language-model integration, and observable distributed data pipelines.",
			},
		},
		FeaturesHeading:   "Explore the Platform",
		FeaturesLead:      "Each module switches on through environment variables and degrades safely when it is not configured.",
		FeatureOpen:       "Open",
		FormSending:       "Sending…",
		ChatTitle:         "Department AI Chat",
		ChatSubtitle:      "Connects to the configured VK_LLM_* endpoint to answer technical and department questions.",
		ChatNotConfigured: "AI not configured",
		ChatPromptLabel:   "Your message",
		ChatPromptHint:    "Example: What makes a Go web service stateless and cloud-native?",
		ChatSubmit:        "Send",
		ChatReplyHeading:  "Assistant Reply",
		ChatValidationErr: "Please enter a non-empty message.",
		ChatServiceErr:    "The AI service is currently unavailable. Please try again later.",
		ChatEmptyTitle:    "Start with a question",
		ChatEmptyBody:     "Ask about the department, courses, or software engineering.",
		ChatSuggestLabel:  "Or pick a suggested question:",
		ChatSuggestions: []string{
			"How do you design a stateless Go web service?",
			"Which tests matter most for software quality?",
			"What do students learn in embedded systems?",
		},
		ChatYouLabel:      "You",
		ChatBotLabel:      "Assistant",
		ChatShortcutHint:  "Press Ctrl + Enter to send",
		MailTitle:         "Contact Form",
		MailSubtitle:      "Sends your message to the department through the VibeHub mail gateway when it is linked.",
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
			"The form goes only to the department contact address, through the VibeHub mail gateway.",
			"Inputs are validated server-side for length and format.",
			"Your personal data is never written to logs.",
		},
		AppTitle:          "Linked Components Control Panel",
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
			"auth":     "SSO Authentication",
		},
		FooterTagline:    "A stateless, CDN-free Go showcase built for the software quality course.",
		FooterNavHeading: "Pages",
		FooterStackTitle: "Stack",
		FooterStack:      []string{"Go 1.26 standard library", "html/template + //go:embed", "VibeHub container deploy"},
		FooterDisclaimer: DisclaimerText,
		FooterNoteTR:     "",
		Tracker:          englishTracker(),
		Account:          englishAccount(),
	}
}
