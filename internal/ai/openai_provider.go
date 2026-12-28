package ai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/utils"
	"github.com/golgoth31/gitcomm/pkg/ai/prompt"
	"github.com/golgoth31/gitcomm/pkg/conventional"
	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/responses"
	"github.com/openai/openai-go/v4/shared"
)

const openAIDefaultBaseURL = "https://api.openai.com/v1"

// OpenAIProvider implements AIProvider for OpenAI
type OpenAIProvider struct {
	config    *model.AIProviderConfig
	client    openai.Client
	generator prompt.PromptGenerator
	validator conventional.MessageValidator
}

// NewOpenAIProvider creates a new OpenAI provider
func NewOpenAIProvider(config *model.AIProviderConfig) AIProvider {
	if config.APIKey == "" {
		utils.Logger.Debug().Msg("OpenAI API key not provided")
	}

	return &OpenAIProvider{
		config:    config,
		client:    newOpenAIClient(config, openAIDefaultBaseURL),
		generator: prompt.NewUnifiedPromptGenerator(),
		validator: conventional.NewValidator(),
	}
}

// GenerateCommitMessage generates a commit message using OpenAI Responses API
func (p *OpenAIProvider) GenerateCommitMessage(ctx context.Context, repoState *model.RepositoryState) (string, error) {
	if p.config.APIKey == "" {
		return "", fmt.Errorf("%w: OpenAI API key not configured", utils.ErrAIProviderUnavailable)
	}
	if err := validateProviderEndpoint(endpointOrDefault(p.config.Endpoint, openAIDefaultBaseURL)); err != nil {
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
		modelName = shared.ChatModelGPT4_1Nano
	}

	inputItems := []responses.ResponseInputItemUnionParam{
		{
			OfMessage: &responses.EasyInputMessageParam{
				Role: responses.EasyInputMessageRoleSystem,
				Content: responses.EasyInputMessageContentUnionParam{
					OfString: openai.String(systemMsg),
				},
			},
		},
		{
			OfMessage: &responses.EasyInputMessageParam{
				Role: responses.EasyInputMessageRoleUser,
				Content: responses.EasyInputMessageContentUnionParam{
					OfString: openai.String(userMsg),
				},
			},
		},
	}

	req := responses.ResponseNewParams{
		Model: shared.ResponsesModel(modelName),
		Input: responses.ResponseNewParamsInputUnion{
			OfInputItemList: inputItems,
		},
		Store: openai.Bool(false),
	}
	if p.config.MaxTokens > 0 {
		req.MaxOutputTokens = openai.Int(int64(p.config.MaxTokens))
	}

	resp, err := p.client.Responses.New(ctx, req)
	if err != nil {
		utils.Logger.Debug().Err(err).Msg("Error generating commit message")
		return "", mapOpenAIError(err)
	}

	if resp.Status == responses.ResponseStatusIncomplete {
		return "", errResponseTruncated
	}
	content := resp.OutputText()
	if content == "" {
		return "", errResponseEmpty
	}

	utils.Logger.Debug().Int("output_len", len(content)).Msg("Responses API response received")
	return content, nil
}

// mapOpenAIError maps OpenAI SDK API errors to existing error types
func mapOpenAIError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}

	var apiErr *openai.Error
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return fmt.Errorf("%w: API key invalid: %w", utils.ErrAIProviderUnavailable, err)
		case http.StatusTooManyRequests:
			return fmt.Errorf("%w: rate limit exceeded: %w", utils.ErrAIProviderUnavailable, err)
		case http.StatusNotFound:
			return fmt.Errorf("%w: model not found or no access: %w", utils.ErrAIProviderUnavailable, err)
		}
	}

	errStr := strings.ToLower(err.Error())
	if strings.Contains(errStr, "authentication") ||
		strings.Contains(errStr, "401") ||
		strings.Contains(errStr, "invalid api key") {
		return fmt.Errorf("%w: API key invalid: %w", utils.ErrAIProviderUnavailable, err)
	}
	if strings.Contains(errStr, "rate limit") ||
		strings.Contains(errStr, "429") {
		return fmt.Errorf("%w: rate limit exceeded: %w", utils.ErrAIProviderUnavailable, err)
	}
	if strings.Contains(errStr, "timeout") ||
		strings.Contains(errStr, "deadline") {
		return fmt.Errorf("%w: timeout: %w", utils.ErrAIProviderUnavailable, err)
	}

	return fmt.Errorf("%w: %w", utils.ErrAIProviderUnavailable, err)
}
