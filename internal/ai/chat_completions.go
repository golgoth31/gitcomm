package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/golgoth31/gitcomm/internal/utils"
)

const (
	chatRetryDelay       = 500 * time.Millisecond
	defaultChatMaxTokens = 500
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model     string        `json:"model"`
	Messages  []chatMessage `json:"messages"`
	MaxTokens int           `json:"max_tokens"`
}

// newChatRequest builds a request; maxTokens 0 means defaultChatMaxTokens.
func newChatRequest(model, systemMsg, userMsg string, maxTokens int) chatRequest {
	if maxTokens == 0 {
		maxTokens = defaultChatMaxTokens
	}
	return chatRequest{
		Model:     model,
		Messages:  []chatMessage{{Role: "system", Content: systemMsg}, {Role: "user", Content: userMsg}},
		MaxTokens: maxTokens,
	}
}

// postChatCompletion calls an OpenAI-compatible chat completions URL and returns the
// message text. Rate limits and server errors are retried until attempts run out.
func postChatCompletion(ctx context.Context, client *http.Client, url, apiKey string, request chatRequest, attempts int) (string, error) {
	payload, err := json.Marshal(request)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	for attempt := 1; ; attempt++ {
		status, body, err := postJSON(ctx, client, url, apiKey, payload)
		if err != nil {
			return "", fmt.Errorf("%w: %w", utils.ErrAIProviderUnavailable, err)
		}
		if status == http.StatusOK {
			return parseChatCompletion(body)
		}

		retryable := status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
		if !retryable || attempt >= attempts {
			return "", fmt.Errorf("%w: HTTP Error %d: %s", utils.ErrAIProviderUnavailable, status, truncateForError(body))
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("%w: %w", utils.ErrAIProviderUnavailable, ctx.Err())
		case <-time.After(time.Duration(attempt) * chatRetryDelay):
		}
	}
}

func postJSON(ctx context.Context, client *http.Client, url, apiKey string, payload []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return 0, nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to read API response: %w", err)
	}
	return resp.StatusCode, body, nil
}

func parseChatCompletion(body []byte) (string, error) {
	var response struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return "", fmt.Errorf("%w: failed to decode response: %w", utils.ErrAIProviderUnavailable, err)
	}
	if len(response.Choices) == 0 {
		return "", fmt.Errorf("%w: no response from API", utils.ErrAIProviderUnavailable)
	}

	choice := response.Choices[0]
	if choice.FinishReason == "length" || choice.FinishReason == "model_length" {
		return "", errResponseTruncated
	}
	if choice.Message.Content == "" {
		return "", errResponseEmpty
	}
	return choice.Message.Content, nil
}
