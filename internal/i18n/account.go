package i18n

// AccountText holds the copy for the built-in sign-in and sign-up pages.
type AccountText struct {
	LoginTitle    string
	LoginLead     string
	SignupTitle   string
	SignupLead    string
	NameLabel     string
	EmailLabel    string
	PasswordLabel string
	PasswordHint  string
	LoginButton   string
	SignupButton  string
	NoAccount     string
	SignupLink    string
	HaveAccount   string
	LoginLink     string

	// Error messages. Sign-in failures never say whether the email exists.
	ErrInvalid       string
	ErrLocked        string
	ErrEmailTaken    string
	ErrNameRequired  string
	ErrNameTooLong   string
	ErrEmailInvalid  string
	ErrPasswordShort string
	ErrPasswordLong  string
	ErrService       string
}

func turkishAccount() AccountText {
	// security: these are form labels and messages about passwords, not credentials.
	return AccountText{ //nolint:gosec // G101: UI copy whose field names mention "Password"; no secret values
		LoginTitle:    "Giriş yap",
		LoginLead:     "Takip uygulamasını kullanmak için hesabınızla giriş yapın.",
		SignupTitle:   "Hesap oluştur",
		SignupLead:    "Bir proje yöneticisi sizi projesine eklediğinde o projeyi görürsünüz. Kendi projenizi de oluşturabilirsiniz.",
		NameLabel:     "Ad soyad",
		EmailLabel:    "E-posta",
		PasswordLabel: "Şifre",
		PasswordHint:  "En az 8 karakter.",
		LoginButton:   "Giriş yap",
		SignupButton:  "Hesap oluştur",
		NoAccount:     "Hesabınız yok mu?",
		SignupLink:    "Hesap oluşturun",
		HaveAccount:   "Zaten hesabınız var mı?",
		LoginLink:     "Giriş yapın",

		ErrInvalid:       "E-posta veya şifre hatalı.",
		ErrLocked:        "Çok fazla hatalı deneme yapıldı. 15 dakika sonra tekrar deneyin.",
		ErrEmailTaken:    "Bu e-posta ile zaten bir hesap var. Giriş yapmayı deneyin.",
		ErrNameRequired:  "Adınızı girin.",
		ErrNameTooLong:   "Ad en fazla 80 karakter olabilir.",
		ErrEmailInvalid:  "Geçerli bir e-posta adresi girin.",
		ErrPasswordShort: "Şifre en az 8 karakter olmalı.",
		ErrPasswordLong:  "Şifre en fazla 128 karakter olabilir.",
		ErrService:       "Şu anda işlem yapılamıyor. Lütfen biraz sonra tekrar deneyin.",
	}
}

func englishAccount() AccountText {
	// security: see turkishAccount.
	return AccountText{ //nolint:gosec // G101: UI copy whose field names mention "Password"; no secret values
		LoginTitle:    "Sign in",
		LoginLead:     "Sign in with your account to use the tracker.",
		SignupTitle:   "Create an account",
		SignupLead:    "You see a project once its manager adds you. You can also create your own project.",
		NameLabel:     "Full name",
		EmailLabel:    "Email",
		PasswordLabel: "Password",
		PasswordHint:  "At least 8 characters.",
		LoginButton:   "Sign in",
		SignupButton:  "Create account",
		NoAccount:     "No account yet?",
		SignupLink:    "Create one",
		HaveAccount:   "Already have an account?",
		LoginLink:     "Sign in",

		ErrInvalid:       "Wrong email or password.",
		ErrLocked:        "Too many failed attempts. Try again in 15 minutes.",
		ErrEmailTaken:    "An account with this email already exists. Try signing in.",
		ErrNameRequired:  "Enter your name.",
		ErrNameTooLong:   "Name can be at most 80 characters.",
		ErrEmailInvalid:  "Enter a valid email address.",
		ErrPasswordShort: "Password must be at least 8 characters.",
		ErrPasswordLong:  "Password can be at most 128 characters.",
		ErrService:       "Something went wrong. Please try again shortly.",
	}
}
