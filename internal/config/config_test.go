package config_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
)

func TestLoadFromEnv(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		env            map[string]string
		wantPort       string
		wantErr        error
		wantLLM        bool
		wantMail       bool
		wantAuth       bool
		wantComponents map[string]bool
	}{
		{
			name:     "defaults when environment is empty",
			env:      map[string]string{},
			wantPort: config.DefaultPort,
			wantLLM:  false,
			wantMail: false,
			wantAuth: false,
			wantComponents: map[string]bool{
				"database": false,
				"redis":    false,
				"rustfs":   false,
				"llm":      false,
				"mail":     false,
				"auth":     true, // built-in password sign-in is the default
			},
		},
		{
			name: "custom port and all components configured",
			env: map[string]string{
				"PORT":            "9090",
				"DATABASE_URL":    "postgres://secret-user:secret-pass@db:5432/app",
				"REDIS_URL":       "redis://:secret-redis@cache:6379/0",
				"RUSTFS_ENDPOINT": "https://rustfs.internal",
				"RUSTFS_KEY":      "super-secret-rustfs-key",
				"VK_LLM_BASE_URL": "https://llm.internal",
				"VK_LLM_API_KEY":  "sk-secret-llm",
				"VK_MAIL_API_URL": "http://mail-gateway.internal/send",
				"VK_MAIL_TOKEN":   "secret-mail-token",
				"CONTACT_EMAIL":   "ceng@example.edu",
				"VK_AUTH_URL":     "https://sso.internal",
				"VK_AUTH_PATH":    "proj-1/web",
			},
			wantPort: "9090",
			wantLLM:  true,
			wantMail: true,
			wantAuth: true,
			wantComponents: map[string]bool{
				"database": true,
				"redis":    true,
				"rustfs":   true,
				"llm":      true,
				"mail":     true,
				"auth":     true,
			},
		},
		{
			name: "auth remains disabled when only auth url is set",
			env: map[string]string{
				"VK_AUTH_URL": "https://sso.internal",
			},
			wantPort: config.DefaultPort,
			wantAuth: false,
			wantComponents: map[string]bool{
				"auth": true, // falls back to password sign-in, not SSO
			},
		},
		{
			name: "mail gateway without contact email stays disabled",
			env: map[string]string{
				"VK_MAIL_API_URL": "http://mail-gateway.internal/send",
				"VK_MAIL_TOKEN":   "secret-mail-token",
			},
			wantPort: config.DefaultPort,
			wantMail: false,
			wantComponents: map[string]bool{
				"mail": false,
			},
		},
		{
			name: "session secret shorter than 32 bytes is rejected",
			env: map[string]string{
				"SESSION_SECRET": "too-short",
			},
			wantErr: config.ErrWeakSessionSecret,
		},
		{
			name: "rustfs blank value counts as not configured",
			env: map[string]string{
				"RUSTFS_ENDPOINT": "   ",
			},
			wantPort: config.DefaultPort,
			wantComponents: map[string]bool{
				"rustfs": false,
			},
		},
		{
			name: "invalid non-numeric port",
			env: map[string]string{
				"PORT": "abc",
			},
			wantErr: config.ErrInvalidPort,
		},
		{
			name: "out-of-range port",
			env: map[string]string{
				"PORT": "70000",
			},
			wantErr: config.ErrInvalidPort,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			environ := make([]string, 0, len(tt.env))
			for k, v := range tt.env {
				environ = append(environ, k+"="+v)
			}

			cfg, err := config.LoadFromEnv(
				func(key string) string { return tt.env[key] },
				environ,
			)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("LoadFromEnv() error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadFromEnv() unexpected error = %v", err)
			}

			if got := cfg.Port(); got != tt.wantPort {
				t.Errorf("Port() = %q, want %q", got, tt.wantPort)
			}
			if got := cfg.Addr(); got != ":"+tt.wantPort {
				t.Errorf("Addr() = %q, want %q", got, ":"+tt.wantPort)
			}
			if got := cfg.LLM().IsConfigured(); got != tt.wantLLM {
				t.Errorf("LLM().IsConfigured() = %v, want %v", got, tt.wantLLM)
			}
			if got := cfg.Mail().IsConfigured(); got != tt.wantMail {
				t.Errorf("Mail().IsConfigured() = %v, want %v", got, tt.wantMail)
			}
			if got := cfg.Auth().IsEnabled(); got != tt.wantAuth {
				t.Errorf("Auth().IsEnabled() = %v, want %v", got, tt.wantAuth)
			}

			gotMap := make(map[string]bool, len(cfg.Components()))
			for _, comp := range cfg.Components() {
				gotMap[comp.Key] = comp.IsConfigured
			}
			for key, wantConfigured := range tt.wantComponents {
				if gotMap[key] != wantConfigured {
					t.Errorf("component %q IsConfigured = %v, want %v", key, gotMap[key], wantConfigured)
				}
			}
		})
	}
}

func TestLoadFromEnv_LLMModel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		env        map[string]string
		wantModel  string
		wantModels []string
	}{
		{
			name:       "default model when the gateway does not restrict models",
			env:        map[string]string{},
			wantModel:  "gpt-4o-mini",
			wantModels: []string{},
		},
		{
			name:       "LLM_MODEL used when unrestricted",
			env:        map[string]string{"LLM_MODEL": "local-llama"},
			wantModel:  "local-llama",
			wantModels: []string{},
		},
		{
			name:       "first allowed model when no preference",
			env:        map[string]string{"VK_AVAILABLE_LLM_MODELS": `["claude-sonnet","gpt-4o"]`},
			wantModel:  "claude-sonnet",
			wantModels: []string{"claude-sonnet", "gpt-4o"},
		},
		{
			name: "allowed preference wins",
			env: map[string]string{
				"VK_AVAILABLE_LLM_MODELS": `["claude-sonnet","gpt-4o"]`,
				"LLM_MODEL":               "gpt-4o",
			},
			wantModel:  "gpt-4o",
			wantModels: []string{"claude-sonnet", "gpt-4o"},
		},
		{
			name: "preference outside the allowed list is ignored",
			env: map[string]string{
				"VK_AVAILABLE_LLM_MODELS": `["claude-sonnet"]`,
				"LLM_MODEL":               "gpt-4o-mini",
			},
			wantModel:  "claude-sonnet",
			wantModels: []string{"claude-sonnet"},
		},
		{
			name:       "malformed list means unrestricted, not a crash",
			env:        map[string]string{"VK_AVAILABLE_LLM_MODELS": `claude-sonnet`},
			wantModel:  "gpt-4o-mini",
			wantModels: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := config.LoadFromEnv(func(key string) string { return tt.env[key] }, nil)
			if err != nil {
				t.Fatalf("LoadFromEnv() unexpected error = %v", err)
			}
			llm := cfg.LLM()
			if llm.Model != tt.wantModel {
				t.Errorf("Model = %q, want %q", llm.Model, tt.wantModel)
			}
			if !slices.Equal(llm.AvailableModels, tt.wantModels) {
				t.Errorf("AvailableModels = %q, want %q", llm.AvailableModels, tt.wantModels)
			}
		})
	}
}

func TestLoadFromEnv_AuthMode(t *testing.T) {
	t.Parallel()

	sso := map[string]string{"VK_AUTH_URL": "https://sso.internal", "VK_AUTH_PATH": "proj-1/web"}
	with := func(base map[string]string, mode string) map[string]string {
		env := map[string]string{"AUTH_MODE": mode}
		maps.Copy(env, base)
		return env
	}

	tests := []struct {
		name    string
		env     map[string]string
		want    config.AuthMode
		wantErr error
	}{
		{name: "unset without sso means password", env: map[string]string{}, want: config.AuthModePassword},
		{name: "unset with sso means sso", env: sso, want: config.AuthModeSSO},
		{name: "off", env: with(nil, "off"), want: config.AuthModeOff},
		{name: "password wins over sso", env: with(sso, " Password "), want: config.AuthModePassword},
		{name: "explicit sso", env: with(sso, "sso"), want: config.AuthModeSSO},
		{name: "sso without proxy settings", env: with(nil, "sso"), wantErr: config.ErrInvalidAuthMode},
		{name: "unknown value", env: with(nil, "open"), wantErr: config.ErrInvalidAuthMode},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := config.LoadFromEnv(func(k string) string { return tt.env[k] }, nil)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("LoadFromEnv() error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadFromEnv() unexpected error = %v", err)
			}
			if got := cfg.AuthMode(); got != tt.want {
				t.Errorf("AuthMode() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAuthMode_String(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mode config.AuthMode
		want string
	}{
		{name: "unknown", mode: config.AuthModeUnknown, want: "unknown"},
		{name: "off", mode: config.AuthModeOff, want: "off"},
		{name: "password", mode: config.AuthModePassword, want: "password"},
		{name: "sso", mode: config.AuthModeSSO, want: "sso"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.mode.String(); got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoadFromEnv_AuthNormalization(t *testing.T) {
	t.Parallel()

	secret := strings.Repeat("s", config.MinSessionSecretBytes)
	env := map[string]string{
		"VK_AUTH_URL":    "https://vibehub.example/",
		"VK_AUTH_PATH":   "/proj-1/web/",
		"VK_APP_URL":     "https://app.example/",
		"SESSION_SECRET": secret,
	}
	cfg, err := config.LoadFromEnv(func(key string) string { return env[key] }, nil)
	if err != nil {
		t.Fatalf("LoadFromEnv() unexpected error = %v", err)
	}

	want := config.Auth{
		URL:           "https://vibehub.example",
		Path:          "proj-1/web",
		AppURL:        "https://app.example",
		SessionSecret: secret,
	}
	if got := cfg.Auth(); got != want {
		t.Errorf("Auth() = %+v, want %+v", got, want)
	}
}

func TestConfig_ComponentsDefensiveCopy(t *testing.T) {
	t.Parallel()

	cfg, err := config.LoadFromEnv(func(string) string { return "" }, nil)
	if err != nil {
		t.Fatalf("LoadFromEnv() unexpected error = %v", err)
	}

	first := cfg.Components()
	if len(first) == 0 {
		t.Fatal("Components() returned empty slice")
	}
	first[0].IsConfigured = true

	second := cfg.Components()
	if second[0].IsConfigured {
		t.Error("mutating Components() slice affected internal Config state")
	}
}
