// Package config loads runtime configuration from environment variables and
// exposes presence-only status for linked VibeHub platform components without
// retaining or leaking secret values to UI layers.
package config

import (
	"cmp"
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

	defaultLLMModel = "gpt-4o-mini"
	defaultMailPort = "587"
	minPortNumber   = 1
	maxPortNumber   = 65535
)

// ErrInvalidPort indicates that the configured PORT environment variable is
// not a valid TCP port number between 1 and 65535.
var ErrInvalidPort = errors.New("config: invalid port")

// Component represents the configuration presence of a linked platform
// resource. It intentionally stores no secret values.
type Component struct {
	Key          string
	EnvPattern   string
	IsConfigured bool
}

// LLM holds outbound chat backend settings parsed from VK_LLM_* variables.
type LLM struct {
	URL    string
	APIKey string
	Model  string
}

// IsConfigured reports whether the minimum LLM configuration is present.
func (l LLM) IsConfigured() bool {
	return l.URL != ""
}

// Mail holds outbound SMTP settings parsed from VK_MAIL_* variables.
type Mail struct {
	Host string
	Port string
	User string
	Pass string
	From string
	To   string
}

// IsConfigured reports whether the minimum mail configuration is present.
func (m Mail) IsConfigured() bool {
	return m.Host != ""
}

// Auth holds optional SSO settings parsed from VK_AUTH_URL and VK_AUTH_PATH.
type Auth struct {
	URL  string
	Path string
}

// IsEnabled reports whether both VK_AUTH_URL and VK_AUTH_PATH are set.
func (a Auth) IsEnabled() bool {
	return a.URL != "" && a.Path != ""
}

// Config stores validated, immutable runtime settings loaded from the process
// environment.
type Config struct {
	port       string
	llm        LLM
	mail       Mail
	auth       Auth
	components []Component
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

	llmURL := firstNonEmpty(
		getenv("VK_LLM_URL"),
		getenv("VK_LLM_BASE_URL"),
		getenv("VK_LLM_ENDPOINT"),
	)
	llmKey := firstNonEmpty(
		getenv("VK_LLM_API_KEY"),
		getenv("VK_LLM_KEY"),
	)
	llmModel := cmp.Or(strings.TrimSpace(getenv("VK_LLM_MODEL")), defaultLLMModel)

	mailHost := firstNonEmpty(
		getenv("VK_MAIL_HOST"),
		getenv("VK_MAIL_SMTP_HOST"),
	)
	mailPort := cmp.Or(
		firstNonEmpty(getenv("VK_MAIL_PORT"), getenv("VK_MAIL_SMTP_PORT")),
		defaultMailPort,
	)
	mailUser := firstNonEmpty(
		getenv("VK_MAIL_USER"),
		getenv("VK_MAIL_USERNAME"),
	)
	mailPass := firstNonEmpty(
		getenv("VK_MAIL_PASS"),
		getenv("VK_MAIL_PASSWORD"),
	)
	mailFrom := strings.TrimSpace(getenv("VK_MAIL_FROM"))
	mailTo := cmp.Or(strings.TrimSpace(getenv("VK_MAIL_TO")), mailFrom)

	authURL := strings.TrimSpace(getenv("VK_AUTH_URL"))
	authPath := strings.TrimSpace(getenv("VK_AUTH_PATH"))

	llmCfg := LLM{
		URL:    llmURL,
		APIKey: llmKey,
		Model:  llmModel,
	}
	mailCfg := Mail{
		Host: mailHost,
		Port: mailPort,
		User: mailUser,
		Pass: mailPass,
		From: mailFrom,
		To:   mailTo,
	}
	authCfg := Auth{
		URL:  authURL,
		Path: authPath,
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
			EnvPattern:   "VK_MAIL_*",
			IsConfigured: mailCfg.IsConfigured(),
		},
		{
			Key:          "auth",
			EnvPattern:   "VK_AUTH_URL + VK_AUTH_PATH",
			IsConfigured: authCfg.IsEnabled(),
		},
	}

	return &Config{
		port:       port,
		llm:        llmCfg,
		mail:       mailCfg,
		auth:       authCfg,
		components: components,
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

// LLM returns the parsed LLM backend configuration.
func (c *Config) LLM() LLM {
	return c.llm
}

// Mail returns the parsed SMTP mail configuration.
func (c *Config) Mail() Mail {
	return c.mail
}

// Auth returns the parsed optional SSO configuration.
func (c *Config) Auth() Auth {
	return c.auth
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
