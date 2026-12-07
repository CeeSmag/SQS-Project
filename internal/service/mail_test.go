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

const testMailToken = "vk-mail-token-secret"

// gatewayCall records what the fake mail gateway received.
type gatewayCall struct {
	mu      sync.Mutex
	calls   int
	method  string
	auth    string
	ctype   string
	payload map[string]any
}

func newFakeGateway(t *testing.T, status int) (*httptest.Server, *gatewayCall) {
	t.Helper()

	rec := &gatewayCall{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read", http.StatusBadRequest)
			return
		}
		var payload map[string]any
		if err := json.Unmarshal(raw, &payload); err != nil {
			http.Error(w, "json", http.StatusBadRequest)
			return
		}
		rec.mu.Lock()
		rec.calls++
		rec.method = r.Method
		rec.auth = r.Header.Get("Authorization")
		rec.ctype = r.Header.Get("Content-Type")
		rec.payload = payload
		rec.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"data":{"queue_id":"q-1","status":"queued"}}`)
	}))
	t.Cleanup(ts.Close)
	return ts, rec
}

func TestMailService_IsConfigured(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  config.Mail
		want bool
	}{
		{name: "nothing set", cfg: config.Mail{}, want: false},
		{name: "gateway without recipient", cfg: config.Mail{APIURL: "http://mail", Token: "t"}, want: false},
		{name: "recipient without token", cfg: config.Mail{APIURL: "http://mail", To: "ceng@example.edu"}, want: false},
		{name: "gateway and recipient", cfg: config.Mail{APIURL: "http://mail", Token: "t", To: "ceng@example.edu"}, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := service.NewMailService(tt.cfg, nil).IsConfigured(); got != tt.want {
				t.Errorf("IsConfigured() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMailService_Send(t *testing.T) {
	t.Parallel()

	valid := service.MailMessage{Name: "Ada", Email: "ada@example.com", Subject: "Lab visit", Body: "Hello CENG"}

	tests := []struct {
		name          string
		unconfigured  bool
		gatewayStatus int
		msg           service.MailMessage
		wantErr       error
		wantAnyErr    bool
		wantCalls     int
	}{
		{
			name:         "not configured never calls the gateway",
			unconfigured: true,
			msg:          valid,
			wantErr:      service.ErrMailNotConfigured,
		},
		{
			name:          "rejects missing fields",
			gatewayStatus: http.StatusAccepted,
			msg:           service.MailMessage{Name: "Ada", Subject: "Hi", Body: "Hello"},
			wantErr:       service.ErrInvalidMailInput,
		},
		{
			name:          "rejects subject header injection",
			gatewayStatus: http.StatusAccepted,
			msg:           service.MailMessage{Name: "Ada", Email: "ada@example.com", Subject: "Hi\r\nBcc: x@evil", Body: "Hello"},
			wantErr:       service.ErrInvalidMailInput,
		},
		{
			name:          "rejects invalid email",
			gatewayStatus: http.StatusAccepted,
			msg:           service.MailMessage{Name: "Ada", Email: "not-an-email", Subject: "Hi", Body: "Hello"},
			wantErr:       service.ErrInvalidMailInput,
		},
		{
			name:          "queues a valid message",
			gatewayStatus: http.StatusAccepted,
			msg:           valid,
			wantCalls:     1,
		},
		{
			name:          "gateway refusal is an error",
			gatewayStatus: http.StatusTooManyRequests,
			msg:           valid,
			wantAnyErr:    true,
			wantCalls:     1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ts, calls := newFakeGateway(t, tt.gatewayStatus)
			cfg := config.Mail{APIURL: ts.URL + "/mail/send", Token: testMailToken, To: "ceng@example.edu"}
			if tt.unconfigured {
				cfg = config.Mail{}
			}

			err := service.NewMailService(cfg, ts.Client()).Send(t.Context(), tt.msg)
			switch {
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Send() error = %v, want %v", err, tt.wantErr)
				}
			case tt.wantAnyErr:
				if err == nil {
					t.Fatal("Send() error = nil, want gateway error")
				}
				if strings.Contains(err.Error(), testMailToken) || strings.Contains(err.Error(), ts.URL) {
					t.Errorf("Send() error leaks token or gateway address: %v", err)
				}
			case err != nil:
				t.Fatalf("Send() unexpected error = %v", err)
			}

			calls.mu.Lock()
			defer calls.mu.Unlock()
			if calls.calls != tt.wantCalls {
				t.Fatalf("gateway calls = %d, want %d", calls.calls, tt.wantCalls)
			}
			if tt.wantCalls == 0 || tt.wantAnyErr {
				return
			}

			if calls.method != http.MethodPost || calls.auth != "Bearer "+testMailToken || calls.ctype != "application/json" {
				t.Errorf("request = %s auth=%q type=%q, want POST with bearer token and JSON", calls.method, calls.auth, calls.ctype)
			}
			if _, hasFrom := calls.payload["from"]; hasFrom {
				t.Error("payload has a from field; the gateway chooses the sender")
			}
			to, ok := calls.payload["to"].([]any)
			if !ok || len(to) != 1 || to[0] != "ceng@example.edu" {
				t.Errorf("payload to = %v, want [ceng@example.edu]", calls.payload["to"])
			}
			if subject, _ := calls.payload["subject"].(string); subject != "[Okan CENG Showcase] Lab visit" {
				t.Errorf("payload subject = %q", subject)
			}
			text, _ := calls.payload["text"].(string)
			if !strings.Contains(text, "Ada <ada@example.com>") || !strings.Contains(text, "Hello CENG") {
				t.Errorf("payload text = %q, want sender and message", text)
			}
		})
	}
}

func TestMailService_SendTransportErrorHidesGatewayAddress(t *testing.T) {
	t.Parallel()

	// Port 1 on localhost refuses connections, producing a *url.Error that
	// would normally embed the internal gateway address.
	const internalURL = "http://127.0.0.1:1/internal/mail"
	cfg := config.Mail{APIURL: internalURL, Token: testMailToken, To: "ceng@example.edu"}

	err := service.NewMailService(cfg, nil).Send(t.Context(), service.MailMessage{
		Name: "Ada", Email: "ada@example.com", Subject: "Hi", Body: "Hello",
	})
	if err == nil {
		t.Fatal("Send() error = nil, want connection error")
	}
	if strings.Contains(err.Error(), "127.0.0.1:1") || strings.Contains(err.Error(), testMailToken) {
		t.Errorf("Send() error leaks gateway address or token: %v", err)
	}
}
