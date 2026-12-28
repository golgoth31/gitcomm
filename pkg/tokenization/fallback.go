package tokenization

import (
	"github.com/golgoth31/gitcomm/internal/model"
)

// FallbackTokenCalculator implements character-based token estimation
type FallbackTokenCalculator struct{}

// NewFallbackTokenCalculator creates a new fallback token calculator
func NewFallbackTokenCalculator() TokenCalculator {
	return &FallbackTokenCalculator{}
}

// Calculate estimates tokens using character-based fallback
// Uses the common approximation: ~4 characters per token
func (f *FallbackTokenCalculator) Calculate(text string) int {
	return len(text) / 4
}

// CalculateForRepositoryState estimates tokens for repository state
func (f *FallbackTokenCalculator) CalculateForRepositoryState(state *model.RepositoryState) (int, error) {
	return f.Calculate(repositoryStateText(state)), nil
}
