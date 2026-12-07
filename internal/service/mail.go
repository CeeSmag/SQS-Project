package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
)

const (
	defaultMailTimeout = 10 * time.Second
	maxNameLength      = 120
	maxSubjectLength   = 200
	maxBodyLength      = 4000
)

var (
	// ErrMailNotConfigured is returned when VK_MAIL_* environment variables are absent.
	ErrMailNotConfigured = errors.New("service: mail not configured")
	// ErrInvalidMailInput is returned when contact form fields fail validation.
	ErrInvalidMailInput = errors.New("service: invalid mail input")
)

// MailMessage represents a validated contact form submission.
type MailMessage struct {
	Name    string
	Email   string
	Subject string
	Body    string
}

// SMTPFunc abstracts SMTP delivery so MailService can be tested without network I/O.
type SMTPFunc func(addr string, auth smtp.Auth, from string, to []string, msg []byte) error

// MailService validates and dispatches contact form messages via SMTP.
type MailService struct {
	cfg    config.Mail
	sendFn SMTPFunc
}

// NewMailService constructs a MailService using the supplied VK_MAIL_* config.
func NewMailService(cfg config.Mail) *MailService {
	return &MailService{
		cfg:    cfg,
		sendFn: smtp.SendMail,
	}
}

// NewMailServiceWithSender constructs a MailService with a custom SMTP sender
// for deterministic testing.
func NewMailServiceWithSender(cfg config.Mail, sendFn SMTPFunc) *MailService {
	sender := sendFn
	if sender == nil {
		sender = smtp.SendMail
	}
	return &MailService{
		cfg:    cfg,
		sendFn: sender,
	}
}

// IsConfigured reports whether VK_MAIL_* SMTP configuration is present.
func (m *MailService) IsConfigured() bool {
	return m.cfg.IsConfigured()
}

// Send validates the message and transmits it over the configured SMTP server.
func (m *MailService) Send(ctx context.Context, msg MailMessage) error {
	if !m.cfg.IsConfigured() {
		return ErrMailNotConfigured
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("mail context cancelled: %w", err)
	}

	clean, err := validateMailMessage(msg)
	if err != nil {
		return err
	}

	from := m.cfg.From
	if from == "" {
		from = m.cfg.User
	}
	to := m.cfg.To
	if to == "" {
		to = from
	}
	if from == "" || to == "" {
		return ErrMailNotConfigured
	}

	var auth smtp.Auth
	if m.cfg.User != "" && m.cfg.Pass != "" {
		auth = smtp.PlainAuth("", m.cfg.User, m.cfg.Pass, m.cfg.Host)
	}

	addr := net.JoinHostPort(m.cfg.Host, m.cfg.Port)
	raw := formatRFC5322Message(from, to, clean)

	done := make(chan error, 1)
	go func() {
		done <- m.sendFn(addr, auth, from, []string{to}, raw)
	}()

	callCtx, cancel := context.WithTimeout(ctx, defaultMailTimeout)
	defer cancel()

	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("sending smtp mail: %w", err)
		}
		return nil
	case <-callCtx.Done():
		return fmt.Errorf("sending smtp mail: %w", callCtx.Err())
	}
}

func validateMailMessage(msg MailMessage) (MailMessage, error) {
	name := strings.TrimSpace(msg.Name)
	email := strings.TrimSpace(msg.Email)
	subject := strings.TrimSpace(msg.Subject)
	body := strings.TrimSpace(msg.Body)

	isMissingField := name == "" || email == "" || subject == "" || body == ""
	isTooLong := len(name) > maxNameLength || len(subject) > maxSubjectLength || len(body) > maxBodyLength
	hasHeaderBreak := hasCRLF(name) || hasCRLF(email) || hasCRLF(subject)
	if isMissingField || isTooLong || hasHeaderBreak {
		return MailMessage{}, ErrInvalidMailInput
	}

	parsedAddr, err := mail.ParseAddress(email)
	if err != nil || parsedAddr.Address == "" || hasCRLF(parsedAddr.Address) {
		return MailMessage{}, ErrInvalidMailInput
	}

	return MailMessage{
		Name:    name,
		Email:   parsedAddr.Address,
		Subject: subject,
		Body:    body,
	}, nil
}

func hasCRLF(s string) bool {
	return strings.ContainsAny(s, "\r\n")
}

func formatRFC5322Message(from, to string, msg MailMessage) []byte {
	var b strings.Builder
	b.WriteString("From: ")
	b.WriteString(from)
	b.WriteString("\r\nTo: ")
	b.WriteString(to)
	b.WriteString("\r\nReply-To: ")
	b.WriteString(msg.Email)
	b.WriteString("\r\nSubject: [Okan CENG Showcase] ")
	b.WriteString(msg.Subject)
	b.WriteString("\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n")
	b.WriteString("Sender: ")
	b.WriteString(msg.Name)
	b.WriteString(" <")
	b.WriteString(msg.Email)
	b.WriteString(">\r\n\r\n")
	b.WriteString(msg.Body)
	b.WriteString("\r\n")
	return []byte(b.String())
}
