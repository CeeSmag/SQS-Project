// Package config loads runtime configuration from environment variables and
// exposes presence-only status for linked VibeHub platform components without
// retaining or leaking secret values to UI layers.
package config

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

const (
	// DefaultPort is the fallback TCP port used when PORT is unset.
	DefaultPort = "8080"

	// MinSessionSecretBytes is the shortest SESSION_SECRET accepted for signing
	// login session cookies (256 bits).
	MinSessionSecretBytes = 32

	defaultLLMModel = "gpt-4o-mini"
	minPortNumber   = 1
	maxPortNumber   = 65535
)

var (
	// ErrInvalidPort indicates that the configured PORT environment variable is
	// not a valid TCP port number between 1 and 65535.
	ErrInvalidPort = errors.New("config: invalid port")
	// ErrInvalidAuthMode indicates that AUTH_MODE is not off, password or sso,
	// or is sso while VK_AUTH_URL or VK_AUTH_PATH is missing.
	ErrInvalidAuthMode = errors.New("config: invalid auth mode")
	// ErrWeakSessionSecret indicates that SESSION_SECRET is set but shorter than
	// MinSessionSecretBytes, which would make session cookies forgeable.
	ErrWeakSessionSecret = errors.New("config: session secret too short")
)

// Component represents the configuration presence of a linked platform
// resource. It intentionally stores no secret values.
type Component struct {
	Key          string
	EnvPattern   string
	IsConfigured bool
}

// LLM holds outbound chat backend settings. On VibeHub the AI gateway injects
// VK_LLM_BASE_URL, VK_LLM_API_KEY and VK_AVAILABLE_LLM_MODELS.
type LLM struct {
	URL    string
	APIKey string
	// Model is the model sent to the gateway: LLM_MODEL when it is allowed,
	// otherwise the first allowed model, otherwise a default when the
	// platform does not restrict models.
	Model string
	// AvailableModels lists the models the gateway key may call, parsed from
	// the VK_AVAILABLE_LLM_MODELS JSON array; empty means unrestricted.
	AvailableModels []string
}

// IsConfigured reports whether the minimum LLM configuration is present.
func (l LLM) IsConfigured() bool {
	return l.URL != ""
}

// Mail holds settings for the VibeHub mail gateway. The platform injects
// VK_MAIL_API_URL and VK_MAIL_TOKEN when mail is enabled for the service; the
// gateway picks the sender, so only the recipient inbox (CONTACT_EMAIL) is set
// by the operator.
type Mail struct {
	APIURL string
	Token  string
	To     string
}

// IsConfigured reports whether the gateway is linked and a recipient is set.
func (m Mail) IsConfigured() bool {
	return m.APIURL != "" && m.Token != "" && m.To != ""
}

// Auth holds VibeHub login proxy settings. The platform injects VK_AUTH_URL,
// VK_AUTH_PATH and VK_APP_URL when "Require authentication" is enabled.
type Auth struct {
	URL  string
	Path string
	// AppURL is the service's public origin (VK_APP_URL), used to build the
	// absolute return_to address the login proxy requires.
	AppURL string
	// SessionSecret signs session cookies (SESSION_SECRET). When empty, a
	// random per-process key is used, so sessions end on restart and are not
	// shared between replicas.
	SessionSecret string
}

// IsEnabled reports whether both VK_AUTH_URL and VK_AUTH_PATH are set.
func (a Auth) IsEnabled() bool {
	return a.URL != "" && a.Path != ""
}

// AuthMode selects how users sign in.
type AuthMode int

const (
	// AuthModeUnknown is the zero value; Load never returns it.
	AuthModeUnknown AuthMode = iota
	// AuthModeOff disables sign-in: every visitor acts as one local user.
	// Meant for local development only (AUTH_MODE=off).
	AuthModeOff
	// AuthModePassword uses the app's own accounts with email and password.
	// It is the default because the university's VibeHub setup has no SSO
	// provider.
	AuthModePassword
	// AuthModeSSO uses the VibeHub login proxy. It is chosen when AUTH_MODE
	// is unset and VK_AUTH_URL and VK_AUTH_PATH are injected.
	AuthModeSSO
)

// String returns the AUTH_MODE spelling of m.
func (m AuthMode) String() string {
	switch m {
	case AuthModeOff:
		return "off"
	case AuthModePassword:
		return "password"
	case AuthModeSSO:
		return "sso"
	default:
		return "unknown"
	}
}

// Config stores validated, immutable runtime settings loaded from the process
// environment.
type Config struct {
	port        string
	databaseURL string
	llm         LLM
	mail        Mail
	auth        Auth
	authMode    AuthMode
	components  []Component
}

// Load reads configuration from the current process environment.
func Load() (*Config, error) {
	return LoadFromEnv(os.Getenv, os.Environ())
}

// LoadFromEnv constructs a validated Config from the supplied lookup function
// and raw KEY=VALUE environment entries, allowing deterministic unit tests
// without mutating process-wide environment variables.
func LoadFromEnv(
	getenv func(string) string,
	environ []string,
) (*Config, error) {
	rawPort := strings.TrimSpace(getenv("PORT"))
	port := cmp.Or(rawPort, DefaultPort)
	if err := validatePort(port); err != nil {
		return nil, err
	}

	sessionSecret := strings.TrimSpace(getenv("SESSION_SECRET"))
	if sessionSecret != "" && len(sessionSecret) < MinSessionSecretBytes {
		return nil, fmt.Errorf("%w: need at least %d bytes", ErrWeakSessionSecret, MinSessionSecretBytes)
	}

	availableModels := parseModelList(getenv("VK_AVAILABLE_LLM_MODELS"))
	llmCfg := LLM{
		URL: firstNonEmpty(
			getenv("VK_LLM_BASE_URL"),
			getenv("VK_LLM_URL"),
			getenv("VK_LLM_ENDPOINT"),
		),
		APIKey: firstNonEmpty(
			getenv("VK_LLM_API_KEY"),
			getenv("VK_LLM_KEY"),
		),
		Model: chooseModel(
			firstNonEmpty(getenv("LLM_MODEL"), getenv("VK_LLM_MODEL")),
			availableModels,
		),
		AvailableModels: availableModels,
	}
	mailCfg := Mail{
		APIURL: strings.TrimSpace(getenv("VK_MAIL_API_URL")),
		Token:  strings.TrimSpace(getenv("VK_MAIL_TOKEN")),
		To:     strings.TrimSpace(getenv("CONTACT_EMAIL")),
	}
	authCfg := Auth{
		URL:           strings.TrimRight(strings.TrimSpace(getenv("VK_AUTH_URL")), "/"),
		Path:          strings.Trim(strings.TrimSpace(getenv("VK_AUTH_PATH")), "/"),
		AppURL:        strings.TrimRight(strings.TrimSpace(getenv("VK_APP_URL")), "/"),
		SessionSecret: sessionSecret,
	}
	authMode, err := parseAuthMode(getenv("AUTH_MODE"), authCfg.IsEnabled())
	if err != nil {
		return nil, err
	}

	components := []Component{
		{
			Key:          "database",
			EnvPattern:   "DATABASE_URL",
			IsConfigured: strings.TrimSpace(getenv("DATABASE_URL")) != "",
		},
		{
			Key:          "redis",
			EnvPattern:   "REDIS_URL",
			IsConfigured: strings.TrimSpace(getenv("REDIS_URL")) != "",
		},
		{
			Key:          "rustfs",
			EnvPattern:   "RUSTFS_*",
			IsConfigured: hasEnvPrefix(environ, "RUSTFS_"),
		},
		{
			Key:          "llm",
			EnvPattern:   "VK_LLM_*",
			IsConfigured: llmCfg.IsConfigured(),
		},
		{
			Key:          "mail",
			EnvPattern:   "VK_MAIL_* + CONTACT_EMAIL",
			IsConfigured: mailCfg.IsConfigured(),
		},
		{
			Key:          "auth",
			EnvPattern:   "AUTH_MODE / VK_AUTH_URL + VK_AUTH_PATH",
			IsConfigured: authMode != AuthModeOff,
		},
	}

	return &Config{
		port:        port,
		databaseURL: strings.TrimSpace(getenv("DATABASE_URL")),
		llm:         llmCfg,
		mail:        mailCfg,
		auth:        authCfg,
		authMode:    authMode,
		components:  components,
	}, nil
}

// Port returns the validated TCP port string without a leading colon.
func (c *Config) Port() string {
	return c.port
}

// Addr returns the HTTP listen address formatted as ":<port>".
func (c *Config) Addr() string {
	return ":" + c.port
}

// LLM returns the parsed LLM backend configuration with its own copy of the
// allowed model list.
func (c *Config) LLM() LLM {
	llm := c.llm
	llm.AvailableModels = slices.Clone(c.llm.AvailableModels)
	return llm
}

// Mail returns the parsed mail gateway configuration.
func (c *Config) Mail() Mail {
	return c.mail
}

// Auth returns the parsed optional SSO configuration.
func (c *Config) Auth() Auth {
	return c.auth
}

// AuthMode returns how users sign in, resolved from AUTH_MODE and the
// presence of VK_AUTH_URL and VK_AUTH_PATH.
func (c *Config) AuthMode() AuthMode {
	return c.authMode
}

// DatabaseURL returns the tracker database connection string injected by the
// VibeHub PostgreSQL component, or "" when none is linked. It carries the
// database password: never log it or render it.
func (c *Config) DatabaseURL() string {
	return c.databaseURL
}

// Components returns a defensive copy of linked platform component presence
// flags so callers cannot mutate internal configuration state.
func (c *Config) Components() []Component {
	return slices.Clone(c.components)
}

func validatePort(port string) error {
	n, err := strconv.Atoi(port)
	if err != nil || n < minPortNumber || n > maxPortNumber {
		return fmt.Errorf("%w: %q", ErrInvalidPort, port)
	}
	return nil
}

// parseModelList decodes VK_AVAILABLE_LLM_MODELS. Malformed JSON is treated as
// "no restriction" rather than a startup failure: the gateway still rejects a
// model it does not allow, and the chat page reports that without crashing.
func parseModelList(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []string{}
	}
	var parsed []string
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return []string{}
	}
	models := make([]string, 0, len(parsed))
	for _, m := range parsed {
		if name := strings.TrimSpace(m); name != "" {
			models = append(models, name)
		}
	}
	return models
}

// chooseModel honours the operator's preference only when the gateway allows
// it, so a stale LLM_MODEL never turns every chat request into an error.
func chooseModel(preferred string, available []string) string {
	if len(available) == 0 {
		return cmp.Or(preferred, defaultLLMModel)
	}
	if slices.Contains(available, preferred) {
		return preferred
	}
	return available[0]
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		trimmed := strings.TrimSpace(v)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func hasEnvPrefix(environ []string, prefix string) bool {
	for _, entry := range environ {
		key, val, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if strings.HasPrefix(key, prefix) && strings.TrimSpace(val) != "" {
			return true
		}
	}
	return false
}

// parseAuthMode resolves AUTH_MODE. Unset means SSO when the login proxy is
// configured and password accounts otherwise.
func parseAuthMode(raw string, isSSOConfigured bool) (AuthMode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		if isSSOConfigured {
			return AuthModeSSO, nil
		}
		return AuthModePassword, nil
	case "off":
		return AuthModeOff, nil
	case "password":
		return AuthModePassword, nil
	case "sso":
		if !isSSOConfigured {
			return AuthModeUnknown, fmt.Errorf("%w: sso needs VK_AUTH_URL and VK_AUTH_PATH", ErrInvalidAuthMode)
		}
		return AuthModeSSO, nil
	default:
		return AuthModeUnknown, fmt.Errorf("%w: want off, password or sso", ErrInvalidAuthMode)
	}
}
