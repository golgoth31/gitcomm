package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/utils"
	"github.com/golgoth31/gitcomm/pkg/ai/prompt"
	"github.com/golgoth31/gitcomm/pkg/conventional"
)

// AnthropicProvider implements AIProvider for Anthropic
type AnthropicProvider struct {
	config    *model.AIProviderConfig
	client    anthropic.Client
	generator prompt.PromptGenerator
	validator conventional.MessageValidator
}

// NewAnthropicProvider creates a new Anthropic provider
func NewAnthropicProvider(config *model.AIProviderConfig) AIProvider {
	if config.APIKey == "" {
		utils.Logger.Debug().Msg("Anthropic API key not provided")
	}

	timeout := providerTimeout(config.Timeout)
	opts := []option.RequestOption{
		option.WithAPIKey(config.APIKey),
		option.WithHTTPClient(newAIHTTPClient(timeout)),
		option.WithRequestTimeout(timeout),
	}
	if config.Endpoint != "" {
		opts = append(opts, option.WithBaseURL(config.Endpoint))
	}

	client := anthropic.NewClient(opts...)

	return &AnthropicProvider{
		config:    config,
		client:    client,
		generator: prompt.NewUnifiedPromptGenerator(),
		validator: conventional.NewValidator(),
	}
}

// GenerateCommitMessage generates a commit message using Anthropic
func (p *AnthropicProvider) GenerateCommitMessage(ctx context.Context, repoState *model.RepositoryState) (string, error) {
	if p.config.APIKey == "" {
		return "", fmt.Errorf("%w: Anthropic API key not configured", utils.ErrAIProviderUnavailable)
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
		modelName = "claude-3-opus-20240229"
	}

	maxTokens := p.config.MaxTokens
	if maxTokens == 0 {
		maxTokens = 500
	}

	req := anthropic.MessageNewParams{
		Model: anthropic.Model(modelName),
		System: []anthropic.TextBlockParam{
			{Text: systemMsg},
		},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.ContentBlockParamUnion{
				OfText: &anthropic.TextBlockParam{
					Text: userMsg,
				},
			}),
		},
		MaxTokens: int64(maxTokens),
	}

	resp, err := p.client.Messages.New(ctx, req)
	if err != nil {
		return "", p.mapSDKError(err)
	}

	if len(resp.Content) == 0 {
		return "", fmt.Errorf("%w: no response from API", utils.ErrAIProviderUnavailable)
	}

	content := resp.Content[0].Text
	if content == "" {
		return "", fmt.Errorf("%w: empty response from API", utils.ErrAIProviderUnavailable)
	}

	return content, nil
}

func (p *AnthropicProvider) mapSDKError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}

	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case 401, 403:
			return fmt.Errorf("%w: API key invalid", utils.ErrAIProviderUnavailable)
		case 429:
			return fmt.Errorf("%w: rate limit exceeded", utils.ErrAIProviderUnavailable)
		}
	}

	errStr := strings.ToLower(err.Error())
	if strings.Contains(errStr, "authentication") || strings.Contains(errStr, "401") {
		return fmt.Errorf("%w: API key invalid", utils.ErrAIProviderUnavailable)
	}
	if strings.Contains(errStr, "rate limit") || strings.Contains(errStr, "429") {
		return fmt.Errorf("%w: rate limit exceeded", utils.ErrAIProviderUnavailable)
	}
	if strings.Contains(errStr, "timeout") || strings.Contains(errStr, "deadline") {
		return fmt.Errorf("%w: timeout", utils.ErrAIProviderUnavailable)
	}

	return fmt.Errorf("%w: %v", utils.ErrAIProviderUnavailable, err)
}
