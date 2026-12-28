package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gage-technologies/mistral-go"
	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/utils"
	"github.com/golgoth31/gitcomm/pkg/ai/prompt"
	"github.com/golgoth31/gitcomm/pkg/conventional"
)

// MistralProvider implements AIProvider for Mistral AI
type MistralProvider struct {
	config    *model.AIProviderConfig
	client    *mistral.MistralClient
	generator prompt.PromptGenerator
	validator conventional.MessageValidator
}

// NewMistralProvider creates a new Mistral provider
func NewMistralProvider(config *model.AIProviderConfig) AIProvider {
	if config.APIKey == "" {
		utils.Logger.Debug().Msg("Mistral API key not provided")
	}

	timeout := providerTimeout(config.Timeout)
	endpoint := config.Endpoint
	retries := mistral.DefaultMaxRetries
	if endpoint != "" {
		retries = 1
	}

	client := mistral.NewMistralClient(config.APIKey, endpoint, retries, timeout)

	return &MistralProvider{
		config:    config,
		client:    client,
		generator: prompt.NewUnifiedPromptGenerator(),
		validator: conventional.NewValidator(),
	}
}

// GenerateCommitMessage generates a commit message using Mistral AI
func (p *MistralProvider) GenerateCommitMessage(ctx context.Context, repoState *model.RepositoryState) (string, error) {
	if p.config.APIKey == "" {
		return "", fmt.Errorf("%w: Mistral API key not configured", utils.ErrAIProviderUnavailable)
	}
	if p.config.Endpoint != "" {
		if err := validateProviderEndpoint(p.config.Endpoint); err != nil {
			return "", err
		}
	}

	systemMsg, err := p.generator.GenerateSystemMessage(p.validator)
	if err != nil {
		return "", fmt.Errorf("failed to generate system message: %w", err)
	}

	userMsg, err := p.generator.GenerateUserMessage(repoState)
	if err != nil {
		return "", fmt.Errorf("failed to generate user message: %w", err)
	}

	modelName := p.config.Model
	if modelName == "" {
		modelName = "mistral-large-latest"
	}

	maxTokens := p.config.MaxTokens
	if maxTokens == 0 {
		maxTokens = 500
	}

	messages := []mistral.ChatMessage{
		{Role: mistral.RoleSystem, Content: systemMsg},
		{Role: mistral.RoleUser, Content: userMsg},
	}

	params := mistral.DefaultChatRequestParams
	params.MaxTokens = maxTokens

	timeout := providerTimeout(p.config.Timeout)
	callCtx := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		callCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	type chatResult struct {
		resp *mistral.ChatCompletionResponse
		err  error
	}
	resultCh := make(chan chatResult, 1)
	go func() {
		resp, err := p.client.Chat(modelName, messages, &params)
		resultCh <- chatResult{resp: resp, err: err}
	}()

	select {
	case <-callCtx.Done():
		return "", callCtx.Err()
	case result := <-resultCh:
		if result.err != nil {
			return "", p.mapSDKError(result.err)
		}
		if result.resp == nil || len(result.resp.Choices) == 0 {
			return "", fmt.Errorf("%w: no response from API", utils.ErrAIProviderUnavailable)
		}
		content := result.resp.Choices[0].Message.Content
		if content == "" {
			return "", fmt.Errorf("%w: empty response from API", utils.ErrAIProviderUnavailable)
		}
		return content, nil
	}
}

func (p *MistralProvider) mapSDKError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}

	errStr := err.Error()
	lower := strings.ToLower(errStr)

	if strings.Contains(lower, "timeout") ||
		strings.Contains(lower, "deadline") ||
		strings.Contains(lower, "context canceled") {
		return fmt.Errorf("%w: %v", utils.ErrAIProviderUnavailable, err)
	}

	if strings.Contains(errStr, "HTTP Error") {
		return fmt.Errorf("%w: %v", utils.ErrAIProviderUnavailable, err)
	}

	if strings.Contains(lower, "authentication") ||
		strings.Contains(lower, "unauthorized") ||
		strings.Contains(errStr, "401") {
		return fmt.Errorf("%w: check API key and network connection: API key invalid", utils.ErrAIProviderUnavailable)
	}

	return fmt.Errorf("%w: %v", utils.ErrAIProviderUnavailable, err)
}
