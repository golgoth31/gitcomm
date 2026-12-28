package ai

import (
	"context"
	"fmt"

	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/utils"
	"github.com/golgoth31/gitcomm/pkg/ai/prompt"
	"github.com/golgoth31/gitcomm/pkg/conventional"
	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
)

const openRouterDefaultBaseURL = "https://openrouter.ai/api/v1"
const openRouterDefaultModel = "openrouter/auto"
const openRouterDefaultTimeout = defaultAITimeout

// OpenRouterProvider implements AIProvider for OpenRouter
type OpenRouterProvider struct {
	config    *model.AIProviderConfig
	client    openai.Client
	generator prompt.PromptGenerator
	validator conventional.MessageValidator
}

var _ AIProvider = (*OpenRouterProvider)(nil)

// NewOpenRouterProvider creates a new OpenRouter provider
func NewOpenRouterProvider(config *model.AIProviderConfig) AIProvider {
	if config == nil {
		config = &model.AIProviderConfig{}
	}

	if config.APIKey == "" {
		utils.Logger.Debug().Msg("OpenRouter API key not provided")
	}

	baseURL := config.Endpoint
	if baseURL == "" {
		baseURL = openRouterDefaultBaseURL
	}

	timeout := providerTimeout(config.Timeout)
	clientOptions := []option.RequestOption{
		option.WithAPIKey(config.APIKey),
		option.WithBaseURL(baseURL),
		option.WithHTTPClient(newAIHTTPClient(timeout)),
		option.WithRequestTimeout(timeout),
	}
	if endpointUsesLoopbackHTTP(baseURL) {
		clientOptions = append(clientOptions, option.WithUnsafeAllowHTTP())
	}

	client := openai.NewClient(clientOptions...)

	return &OpenRouterProvider{
		config:    config,
		client:    client,
		generator: prompt.NewUnifiedPromptGenerator(),
		validator: conventional.NewValidator(),
	}
}

// GenerateCommitMessage generates a commit message using OpenRouter Chat Completions API
func (p *OpenRouterProvider) GenerateCommitMessage(ctx context.Context, repoState *model.RepositoryState) (string, error) {
	if p.config.APIKey == "" {
		return "", fmt.Errorf("%w: OpenRouter API key not configured", utils.ErrAIProviderUnavailable)
	}

	baseURL := p.config.Endpoint
	if baseURL == "" {
		baseURL = openRouterDefaultBaseURL
	}
	if err := validateProviderEndpoint(baseURL); err != nil {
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

	modelName := p.config.Model
	if modelName == "" {
		modelName = openRouterDefaultModel
	}

	inputItems := []openai.ChatCompletionMessageParamUnion{
		{
			OfSystem: &openai.ChatCompletionSystemMessageParam{
				Content: openai.ChatCompletionSystemMessageParamContentUnion{
					OfString: openai.String(systemMsg),
				},
			},
		},
		{
			OfUser: &openai.ChatCompletionUserMessageParam{
				Content: openai.ChatCompletionUserMessageParamContentUnion{
					OfString: openai.String(userMsg),
				},
			},
		},
	}

	req := openai.ChatCompletionNewParams{
		Model:    openai.ChatModel(modelName),
		Messages: inputItems,
	}

	if p.config.MaxTokens > 0 {
		req.MaxTokens = openai.Int(int64(p.config.MaxTokens))
	}

	resp, err := p.client.Chat.Completions.New(ctx, req)
	if err != nil {
		utils.Logger.Debug().Err(err).Msg("Error generating commit message from OpenRouter")
		return "", mapOpenAIError(err)
	}

	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("%w: empty response from API (no choices)", utils.ErrAIProviderUnavailable)
	}

	choice := resp.Choices[0]
	if choice.Message.Refusal != "" {
		return "", fmt.Errorf("%w: model refused to respond: %s", utils.ErrAIProviderUnavailable, choice.Message.Refusal)
	}

	content := choice.Message.Content
	if content == "" {
		if choice.FinishReason == "length" {
			return "", fmt.Errorf("%w: response truncated (increase max_tokens)", utils.ErrAIProviderUnavailable)
		}
		return "", fmt.Errorf("%w: empty response from API (finish_reason: %s)", utils.ErrAIProviderUnavailable, choice.FinishReason)
	}

	utils.Logger.Debug().Int("choice_content_len", len(content)).Msg("Chat Completions response received")
	return content, nil
}
