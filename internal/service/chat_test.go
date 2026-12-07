package service_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
)

func TestChatService_Ask(t *testing.T) {
	t.Parallel()

	t.Run("returns not configured when llm url missing", func(t *testing.T) {
		t.Parallel()

		svc := service.NewChatService(config.LLM{}, nil)
		if svc.IsConfigured() {
			t.Fatal("IsConfigured() = true, want false")
		}

		_, err := svc.Ask(t.Context(), "hello")
		if !errors.Is(err, service.ErrChatNotConfigured) {
			t.Fatalf("Ask() error = %v, want %v", err, service.ErrChatNotConfigured)
		}
	})

	t.Run("rejects empty or oversized prompt", func(t *testing.T) {
		t.Parallel()

		svc := service.NewChatService(config.LLM{URL: "https://llm.example"}, nil)
		for _, prompt := range []string{"", "   ", strings.Repeat("a", 2001)} {
			_, err := svc.Ask(t.Context(), prompt)
			if !errors.Is(err, service.ErrInvalidPrompt) {
				t.Errorf("Ask(%d bytes) error = %v, want %v", len(prompt), err, service.ErrInvalidPrompt)
			}
		}
	})

	t.Run("sends bearer token and returns assistant reply", func(t *testing.T) {
		t.Parallel()

		var gotAuth string
		var gotPath string

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			gotPath = r.URL.Path
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{
					{
						"message": map[string]string{
							"role":    "assistant",
							"content": "Go services stay stateless by storing state externally.",
						},
					},
				},
			})
		}))
		defer ts.Close()

		svc := service.NewChatService(
			config.LLM{
				URL:    ts.URL + "/v1",
				APIKey: "test-token",
				Model:  "test-model",
			},
			ts.Client(),
		)

		reply, err := svc.Ask(t.Context(), "How do Go services stay stateless?")
		if err != nil {
			t.Fatalf("Ask() unexpected error = %v", err)
		}
		if gotAuth != "Bearer test-token" {
			t.Errorf("Authorization header = %q, want %q", gotAuth, "Bearer test-token")
		}
		if gotPath != "/v1/chat/completions" {
			t.Errorf("request path = %q, want %q", gotPath, "/v1/chat/completions")
		}
		if !strings.Contains(reply, "stateless") {
			t.Errorf("reply = %q, want substring %q", reply, "stateless")
		}
	})

	t.Run("returns error on upstream non-2xx status", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		}))
		defer ts.Close()

		svc := service.NewChatService(
			config.LLM{
				URL:   ts.URL + "/chat/completions",
				Model: "test-model",
			},
			ts.Client(),
		)

		_, err := svc.Ask(t.Context(), "ping")
		if err == nil {
			t.Fatal("Ask() error = nil, want upstream status error")
		}
	})
}

func TestChatService_AskEndpointAndModel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		urlPath  string
		wantPath string
	}{
		{name: "vibehub gateway root gets /v1 added", urlPath: "", wantPath: "/v1/chat/completions"},
		{name: "gateway root with trailing slash", urlPath: "/", wantPath: "/v1/chat/completions"},
		{name: "api root ending in /v1", urlPath: "/v1", wantPath: "/v1/chat/completions"},
		{name: "full completions url is used as is", urlPath: "/openai/chat/completions", wantPath: "/openai/chat/completions"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var mu sync.Mutex
			var gotPath, gotModel string
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Model string `json:"model"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					http.Error(w, "json", http.StatusBadRequest)
					return
				}
				mu.Lock()
				gotPath, gotModel = r.URL.Path, req.Model
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`)
			}))
			defer ts.Close()

			svc := service.NewChatService(
				config.LLM{URL: ts.URL + tt.urlPath, APIKey: "k", Model: "claude-sonnet"},
				ts.Client(),
			)
			if _, err := svc.Ask(t.Context(), "ping"); err != nil {
				t.Fatalf("Ask() unexpected error = %v", err)
			}

			mu.Lock()
			defer mu.Unlock()
			if gotPath != tt.wantPath {
				t.Errorf("request path = %q, want %q", gotPath, tt.wantPath)
			}
			if gotModel != "claude-sonnet" {
				t.Errorf("request model = %q, want %q", gotModel, "claude-sonnet")
			}
		})
	}
}
