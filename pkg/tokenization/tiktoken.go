package tokenization

import (
	"github.com/golgoth31/gitcomm/internal/model"
)

// TikTokenCalculator implements tokenization for OpenAI using tiktoken
type TikTokenCalculator struct{}

// NewTikTokenCalculator creates a new OpenAI token calculator
func NewTikTokenCalculator() TokenCalculator {
	return &TikTokenCalculator{}
}

// Calculate estimates tokens using OpenAI's tiktoken (approximation)
// TODO: Integrate actual tiktoken library when Go bindings are available
// For now, using a character-based approximation: ~4 characters per token
func (t *TikTokenCalculator) Calculate(text string) int {
	// Rough approximation: OpenAI tokens are typically ~4 characters
	// This is a simplified version - actual tiktoken would be more accurate
	return len(text) / 4
}

// CalculateForRepositoryState estimates tokens for repository state
func (t *TikTokenCalculator) CalculateForRepositoryState(state *model.RepositoryState) (int, error) {
	return t.Calculate(repositoryStateText(state)), nil
}
