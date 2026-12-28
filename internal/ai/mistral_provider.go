package ai

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/utils"
	"github.com/golgoth31/gitcomm/pkg/ai/prompt"
	"github.com/golgoth31/gitcomm/pkg/conventional"
)

const (
	mistralDefaultBaseURL  = "https://api.mistral.ai"
	mistralChatPath        = "/v1/chat/completions"
	mistralDefaultAttempts = 5
)

// MistralProvider implements AIProvider for Mistral AI
type MistralProvider struct {
	config    *model.AIProviderConfig
	client    *http.Client
	generator prompt.PromptGenerator
	validator conventional.MessageValidator
}

// NewMistralProvider creates a new Mistral provider
func NewMistralProvider(config *model.AIProviderConfig) AIProvider {
	if config.APIKey == "" {
		utils.Logger.Debug().Msg("Mistral API key not provided")
	}

	return &MistralProvider{
		config:    config,
		client:    newAIHTTPClient(config.Timeout),
		generator: prompt.NewUnifiedPromptGenerator(),
		validator: conventional.NewValidator(),
	}
}

// GenerateCommitMessage generates a commit message using Mistral AI
func (p *MistralProvider) GenerateCommitMessage(ctx context.Context, repoState *model.RepositoryState) (string, error) {
	if p.config.APIKey == "" {
		return "", fmt.Errorf("%w: Mistral API key not configured", utils.ErrAIProviderUnavailable)
	}

	endpoint, attempts := p.config.Endpoint, 1
	if endpoint == "" {
		endpoint, attempts = mistralDefaultBaseURL, mistralDefaultAttempts
	}
	if err := validateProviderEndpoint(endpoint); err != nil {
		return "", err
	}
	chatURL, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("%w: invalid endpoint: %w", utils.ErrAIProviderUnavailable, err)
	}
	// Only the scheme and host of a custom endpoint are used.
	chatURL.Path = mistralChatPath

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

	request := newChatRequest(modelName, systemMsg, userMsg, p.config.MaxTokens)
	return postChatCompletion(ctx, p.client, chatURL.String(), p.config.APIKey, request, attempts)
}
