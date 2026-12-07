package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
)

const (
	defaultMailTimeout      = 10 * time.Second
	maxNameLength           = 120
	maxSubjectLength        = 200
	maxBodyLength           = 4000
	maxMailResponseBytes    = 16 << 10
	contactSubjectPrefix    = "[Okan CENG Showcase] "
	contactBodySenderPrefix = "Sender: "
)

var (
	// ErrMailNotConfigured is returned when the VibeHub mail gateway is not
	// linked (VK_MAIL_API_URL / VK_MAIL_TOKEN) or CONTACT_EMAIL is unset.
	ErrMailNotConfigured = errors.New("service: mail not configured")
	// ErrInvalidMailInput is returned when contact form fields fail validation.
	ErrInvalidMailInput = errors.New("service: invalid mail input")

	errMailGatewayTimeout     = errors.New("service: mail gateway timed out")
	errMailGatewayUnreachable = errors.New("service: mail gateway unreachable")
)

// MailMessage represents a validated contact form submission.
type MailMessage struct {
	Name    string
	Email   string
	Subject string
	Body    string
}

type gatewayMailRequest struct {
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
}

// MailService validates contact form messages and hands them to the VibeHub
// mail gateway. The gateway chooses the sender address, so the visitor's
// name and email go into the message text for the department to reply to.
type MailService struct {
	cfg        config.Mail
	httpClient *http.Client
}

// NewMailService constructs a MailService. A nil httpClient gets a client
// with a bounded timeout.
func NewMailService(cfg config.Mail, httpClient *http.Client) *MailService {
	client := httpClient
	if client == nil {
		client = &http.Client{Timeout: defaultMailTimeout}
	}
	return &MailService{
		cfg:        cfg,
		httpClient: client,
	}
}

// IsConfigured reports whether the mail gateway is linked and CONTACT_EMAIL is set.
func (m *MailService) IsConfigured() bool {
	return m.cfg.IsConfigured()
}

// Send validates the message and queues it with the mail gateway. Errors
// never include the gateway token or its cluster-internal address.
func (m *MailService) Send(ctx context.Context, msg MailMessage) error {
	if !m.cfg.IsConfigured() {
		return ErrMailNotConfigured
	}

	clean, err := validateMailMessage(msg)
	if err != nil {
		return err
	}

	body, err := json.Marshal(gatewayMailRequest{
		To:      []string{m.cfg.To},
		Subject: contactSubjectPrefix + clean.Subject,
		Text:    contactBodySenderPrefix + clean.Name + " <" + clean.Email + ">\n\n" + clean.Body + "\n",
	})
	if err != nil {
		return fmt.Errorf("encoding mail request: %w", err)
	}

	callCtx, cancel := context.WithTimeout(ctx, defaultMailTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, m.cfg.APIURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("building mail request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+m.cfg.Token)

	resp, err := m.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("calling mail gateway: %w", describeTransportError(err))
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	// Drain a bounded amount so the connection can be reused; the body is
	// not needed beyond the status code.
	if _, err := io.Copy(io.Discard, io.LimitReader(resp.Body, maxMailResponseBytes)); err != nil {
		return fmt.Errorf("reading mail gateway response: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("mail gateway returned status %d", resp.StatusCode)
	}
	return nil
}

// describeTransportError replaces a transport error with a fixed description:
// both *url.Error and the dial error inside it embed the gateway address, and
// VK_MAIL_API_URL is cluster-internal, so it must not reach logs.
func describeTransportError(err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return errMailGatewayTimeout
	case errors.Is(err, context.Canceled):
		return context.Canceled
	default:
		return errMailGatewayUnreachable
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
