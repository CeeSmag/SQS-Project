package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/store/memory"
)

func TestRun_GracefulShutdownAndProbes(t *testing.T) {
	t.Parallel()

	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening on ephemeral port: %v", err)
	}
	addr := ln.Addr().String()

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- run(
			ctx,
			func(string) string { return "" },
			nil,
			io.Discard,
			ln,
		)
	}()

	// Startup derives one PBKDF2 hash (600k iterations) before serving, which
	// takes seconds under -race on slow CI runners; the listener queues the
	// probe until then.
	client := &http.Client{Timeout: 15 * time.Second}
	for _, path := range []string{"/healthz", "/readyz"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+path, nil)
		if err != nil {
			t.Fatalf("building request for %s: %v", path, err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET %s failed: %v", path, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s status = %d, want %d", path, resp.StatusCode, http.StatusOK)
		}
	}
	client.CloseIdleConnections()

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run() returned error on graceful shutdown: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for graceful shutdown")
	}
}

func TestNewSignIn(t *testing.T) {
	t.Parallel()

	sso := map[string]string{"VK_AUTH_URL": "https://sso.example", "VK_AUTH_PATH": "proj/web"}

	tests := []struct {
		name         string
		env          map[string]string
		wantGate     bool
		wantSSO      bool
		wantAccounts bool
	}{
		{name: "default is built-in accounts", env: map[string]string{}, wantGate: true, wantAccounts: true},
		{name: "off leaves the site open", env: map[string]string{"AUTH_MODE": "off"}, wantGate: false},
		{name: "sso when the proxy is configured", env: sso, wantGate: true, wantSSO: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := config.LoadFromEnv(func(k string) string { return tt.env[k] }, nil)
			if err != nil {
				t.Fatalf("LoadFromEnv() error = %v", err)
			}
			got, err := newSignIn(t.Context(), cfg, memory.New(), slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err != nil {
				t.Fatalf("newSignIn() error = %v", err)
			}
			if (got.gate != nil) != tt.wantGate || (got.sso != nil) != tt.wantSSO || (got.accounts != nil) != tt.wantAccounts {
				t.Errorf("newSignIn() = gate:%v sso:%v accounts:%v, want %v %v %v",
					got.gate != nil, got.sso != nil, got.accounts != nil, tt.wantGate, tt.wantSSO, tt.wantAccounts)
			}
		})
	}
}

func TestRun_RejectsUnknownAuthMode(t *testing.T) {
	t.Parallel()

	env := map[string]string{"AUTH_MODE": "open"}
	err := run(t.Context(), func(k string) string { return env[k] }, nil, io.Discard, nil)
	if !errors.Is(err, config.ErrInvalidAuthMode) {
		t.Errorf("run() error = %v, want ErrInvalidAuthMode", err)
	}
}
