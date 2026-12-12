// Package service implements the VibeHub platform integrations (AI gateway
// chat, mail gateway, and the SSO login proxy) behind small, testable
// boundaries.
package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ceesmag/sqs-project/internal/config"
)

const (
	defaultChatTimeout  = 15 * time.Second
	maxPromptLength     = 2000
	maxLLMResponseBytes = 1 << 20 // 1 MiB cap on upstream LLM response body
)

var (
	// ErrChatNotConfigured is returned when no AI gateway address is configured.
	ErrChatNotConfigured = errors.New("service: ai not configured")
	// ErrInvalidPrompt is returned when a user prompt is empty or exceeds bounds.
	ErrInvalidPrompt = errors.New("service: invalid chat prompt")
)

// ChatService sends user prompts to an OpenAI-compatible endpoint, normally
// the VibeHub AI gateway (VK_LLM_BASE_URL + VK_LLM_API_KEY).
type ChatService struct {
	cfg        config.LLM
	httpClient *http.Client
}

// NewChatService constructs a ChatService with bounded HTTP timeouts.
func NewChatService(cfg config.LLM, httpClient *http.Client) *ChatService {
	client := httpClient
	if client == nil {
		client = &http.Client{
			Timeout: defaultChatTimeout,
		}
	}

	return &ChatService{
		cfg:        cfg,
		httpClient: client,
	}
}

// IsConfigured reports whether the LLM backend has the minimum required config.
func (c *ChatService) IsConfigured() bool {
	return c.cfg.IsConfigured()
}

type chatCompletionRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatCompletionResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}

// Ask sends a prompt to the configured VK_LLM_* endpoint and returns the
// assistant reply text.
func (c *ChatService) Ask(ctx context.Context, prompt string) (string, error) {
	if !c.cfg.IsConfigured() {
		return "", ErrChatNotConfigured
	}

	trimmed := strings.TrimSpace(prompt)
	if trimmed == "" || len(trimmed) > maxPromptLength {
		return "", ErrInvalidPrompt
	}

	callCtx, cancel := context.WithTimeout(ctx, defaultChatTimeout)
	defer cancel()

	payload := chatCompletionRequest{
		Model: c.cfg.Model,
		Messages: []chatMessage{
			{
				Role: "system",
				Content: "You are the assistant in CEE Tracker, a requirements, sprint and test tracker. " +
					"Help the user write clear requirements, acceptance criteria and test steps, and answer briefly.",
			},
			{
				Role:    "user",
				Content: trimmed,
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encoding chat request: %w", err)
	}

	endpoint := buildLLMEndpoint(c.cfg.URL)
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("building chat request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("calling llm endpoint: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	limited := io.LimitReader(resp.Body, maxLLMResponseBytes)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return "", fmt.Errorf("reading llm response: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("llm endpoint returned status %d", resp.StatusCode)
	}

	var parsed chatCompletionResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("decoding llm response: %w", err)
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return "", errors.New("service: empty llm response")
	}

	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

// buildLLMEndpoint accepts a full ".../chat/completions" URL, an API root
// ending in "/v1", or a gateway root without "/v1" (the VibeHub form), and
// returns the chat completions URL.
func buildLLMEndpoint(base string) string {
	trimmed := strings.TrimRight(base, "/")
	switch {
	case strings.HasSuffix(trimmed, "/chat/completions"):
		return trimmed
	case strings.HasSuffix(trimmed, "/v1"):
		return trimmed + "/chat/completions"
	default:
		return trimmed + "/v1/chat/completions"
	}
}
