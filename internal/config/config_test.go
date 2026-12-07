package config_test

import (
	"errors"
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
				"auth":     false,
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
				"VK_LLM_URL":      "https://llm.internal/v1/chat/completions",
				"VK_LLM_API_KEY":  "sk-secret-llm",
				"VK_MAIL_HOST":    "smtp.internal",
				"VK_MAIL_PORT":    "2525",
				"VK_AUTH_URL":     "https://sso.internal",
				"VK_AUTH_PATH":    "/oauth2/start",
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
				"auth": false,
			},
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
