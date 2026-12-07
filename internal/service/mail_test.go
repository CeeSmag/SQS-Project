package service_test

import (
	"errors"
	"net/smtp"
	"strings"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
)

func TestMailService_Send(t *testing.T) {
	t.Parallel()

	configured := config.Mail{
		Host: "smtp.example.local",
		Port: "587",
		User: "noreply@example.local",
		Pass: "app-pass",
		From: "noreply@example.local",
		To:   "ceng@example.local",
	}

	tests := []struct {
		name    string
		cfg     config.Mail
		msg     service.MailMessage
		wantErr error
	}{
		{
			name:    "returns not configured when host is missing",
			cfg:     config.Mail{},
			msg:     service.MailMessage{Name: "Ada", Email: "ada@example.com", Subject: "Hi", Body: "Hello"},
			wantErr: service.ErrMailNotConfigured,
		},
		{
			name:    "rejects missing fields",
			cfg:     configured,
			msg:     service.MailMessage{Name: "Ada", Email: "", Subject: "Hi", Body: "Hello"},
			wantErr: service.ErrInvalidMailInput,
		},
		{
			name:    "rejects invalid email address",
			cfg:     configured,
			msg:     service.MailMessage{Name: "Ada", Email: "not-an-email", Subject: "Hi", Body: "Hello"},
			wantErr: service.ErrInvalidMailInput,
		},
		{
			name:    "rejects crlf header injection in subject",
			cfg:     configured,
			msg:     service.MailMessage{Name: "Ada", Email: "ada@example.com", Subject: "Hi\r\nBcc: evil@example.com", Body: "Hello"},
			wantErr: service.ErrInvalidMailInput,
		},
		{
			name:    "dispatches valid message",
			cfg:     configured,
			msg:     service.MailMessage{Name: "Ada Lovelace", Email: "ada@example.com", Subject: "Lab question", Body: "Hello CENG!"},
			wantErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var gotAddr string
			var gotBody string

			svc := service.NewMailServiceWithSender(
				tt.cfg,
				func(addr string, _ smtp.Auth, _ string, _ []string, msg []byte) error {
					gotAddr = addr
					gotBody = string(msg)
					return nil
				},
			)

			err := svc.Send(t.Context(), tt.msg)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Send() error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Send() unexpected error = %v", err)
			}
			if gotAddr != "smtp.example.local:587" {
				t.Errorf("SMTP addr = %q, want %q", gotAddr, "smtp.example.local:587")
			}
			if !strings.Contains(gotBody, "Hello CENG!") {
				t.Errorf("SMTP body missing message text: %q", gotBody)
			}
		})
	}
}
