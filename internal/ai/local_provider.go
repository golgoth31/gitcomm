package ai

import (
	"context"
	"fmt"
	"net/http"

	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/utils"
	"github.com/golgoth31/gitcomm/pkg/ai/prompt"
	"github.com/golgoth31/gitcomm/pkg/conventional"
)

// LocalProvider implements AIProvider for local models
type LocalProvider struct {
	config    *model.AIProviderConfig
	client    *http.Client
	generator prompt.PromptGenerator
	validator conventional.MessageValidator
}

// NewLocalProvider creates a new local model provider
func NewLocalProvider(config *model.AIProviderConfig) AIProvider {
	if config.Endpoint == "" {
		utils.Logger.Debug().Msg("Local provider endpoint not configured")
	}

	return &LocalProvider{
		config:    config,
		client:    newAIHTTPClient(config.Timeout),
		generator: prompt.NewUnifiedPromptGenerator(),
		validator: conventional.NewValidator(),
	}
}

// GenerateCommitMessage generates a commit message using a local model
func (p *LocalProvider) GenerateCommitMessage(ctx context.Context, repoState *model.RepositoryState) (string, error) {
	if p.config.Endpoint == "" {
		return "", fmt.Errorf("%w: local provider endpoint not configured", utils.ErrAIProviderUnavailable)
	}
	if err := validateProviderEndpoint(p.config.Endpoint); err != nil {
		return "", err
	}

	systemMsg, err := p.generator.GenerateSystemMessage(p.validator)
	if err != nil {
		return "", fmt.Errorf("failed to generate system message: %w", err)
	}

	userMsg, err := p.generator.GenerateUserMessage(repoState)
	if err != nil {
		return "", fmt.Errorf("failed to generate user message: %w", err)
	}

	request := newChatRequest(p.config.Model, systemMsg, userMsg, p.config.MaxTokens)
	return postChatCompletion(ctx, p.client, p.config.Endpoint, p.config.APIKey, request, 1)
}
