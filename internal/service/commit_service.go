package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/golgoth31/gitcomm/internal/ai"
	"github.com/golgoth31/gitcomm/internal/config"
	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/repository"
	"github.com/golgoth31/gitcomm/internal/ui"
	"github.com/golgoth31/gitcomm/internal/utils"
	"github.com/golgoth31/gitcomm/pkg/ai/prompt"
	"github.com/golgoth31/gitcomm/pkg/tokenization"
)

// restoreTimeout bounds restoration after an interruption, so that gitcomm always exits
const restoreTimeout = 3 * time.Second

// prompter asks the user questions; every method returns utils.ErrUserCancelled when aborted
type prompter interface {
	PromptEmptyCommit(ctx context.Context) (bool, error)
	PromptAIUsage(ctx context.Context, tokenCount int) (bool, error)
	PromptAIMessageEdit(ctx context.Context, errors []string) (bool, error)
	PromptAIMessageAcceptanceOptions(ctx context.Context, message string) (ui.AIMessageAcceptance, error)
	PromptRejectChoice(ctx context.Context) (bool, error)
	PromptCommitFailureChoice(ctx context.Context) (ui.CommitFailureChoice, error)
	PromptConfirm(ctx context.Context, message string, defaultValue bool) (bool, error)
	PromptCommitTypeWithPreselection(ctx context.Context, preselectedType string) (string, error)
	PromptScopeWithDefault(ctx context.Context, defaultValue string) (string, error)
	PromptSubjectWithDefault(ctx context.Context, defaultValue string) (string, error)
	PromptBodyWithDefault(ctx context.Context, defaultValue string) (string, error)
	PromptFooterWithDefault(ctx context.Context, defaultValue string) (string, error)
}

// CommitService orchestrates the commit message creation workflow
type CommitService struct {
	gitRepo            repository.GitRepository
	formatter          *FormattingService
	validator          *ValidationService
	prompter           prompter
	options            *model.CommitOptions
	config             *config.Config
	stagedFingerprint  string // Staged content as last left by gitcomm itself
	cachedProvider     ai.AIProvider
	cachedProviderName string
}

// NewCommitService creates a new commit service
func NewCommitService(gitRepo repository.GitRepository, options *model.CommitOptions, cfg *config.Config) *CommitService {
	return &CommitService{
		gitRepo:   gitRepo,
		formatter: NewFormattingService(),
		validator: NewValidationService(),
		prompter:  ui.Prompter{},
		options:   options,
		config:    cfg,
	}
}

func (s *CommitService) resolveProviderName() string {
	if s.options != nil && s.options.AIProvider != "" {
		return s.options.AIProvider
	}
	if s.config != nil && s.config.AI.DefaultProvider != "" {
		return s.config.AI.DefaultProvider
	}
	return "openai"
}

func (s *CommitService) providerFor(providerName string, providerConfig *model.AIProviderConfig) (ai.AIProvider, error) {
	if s.cachedProvider != nil && s.cachedProviderName == providerName {
		return s.cachedProvider, nil
	}

	var aiProvider ai.AIProvider
	switch providerName {
	case "openai":
		aiProvider = ai.NewOpenAIProvider(providerConfig)
	case "anthropic":
		aiProvider = ai.NewAnthropicProvider(providerConfig)
	case "mistral":
		aiProvider = ai.NewMistralProvider(providerConfig)
	case "openrouter":
		aiProvider = ai.NewOpenRouterProvider(providerConfig)
	case "local":
		aiProvider = ai.NewLocalProvider(providerConfig)
	default:
		return nil, fmt.Errorf("%w: unknown provider %s", utils.ErrAIProviderUnavailable, providerName)
	}

	s.cachedProvider = aiProvider
	s.cachedProviderName = providerName
	return aiProvider, nil
}

// CreateCommit orchestrates the complete commit creation workflow.
// Unless a commit is created, the staging state is restored before returning.
func (s *CommitService) CreateCommit(ctx context.Context) (err error) {
	utils.Logger.Debug().Msg("Starting commit creation workflow")

	// Capture pre-CLI staging state for restoration
	preCLIState, err := s.gitRepo.CaptureStagingState(ctx)
	if err != nil {
		return fmt.Errorf("failed to capture staging state: %w", err)
	}

	restoreOnExit := true
	defer func() {
		if !restoreOnExit {
			return
		}
		if restoreErr := s.restoreStagingState(ctx, preCLIState); restoreErr != nil {
			fmt.Fprintf(os.Stderr, "Warning: %v\nCheck git status and unstage files manually if needed.\n", restoreErr)
			err = errors.Join(err, restoreErr)
		}
	}()

	// Auto-stage modified files (always, before any prompts)
	utils.Logger.Debug().Msg("Auto-staging modified files")
	var stagingResult *model.AutoStagingResult
	useAllFiles := s.options != nil && s.options.AutoStage

	if useAllFiles {
		// Stage all files including untracked when -a flag is used
		stagingResult, err = s.gitRepo.StageAllFilesIncludingUntracked(ctx)
	} else {
		// Stage only modified files
		stagingResult, err = s.gitRepo.StageModifiedFiles(ctx)
	}

	if err != nil {
		return fmt.Errorf("failed to stage files: %w", err)
	}
	if s.stagedFingerprint, err = s.gitRepo.StagingFingerprint(ctx); err != nil {
		return fmt.Errorf("failed to capture staging state: %w", err)
	}

	utils.Logger.Debug().Int("staged_count", len(stagingResult.StagedFiles)).Msg("Files auto-staged successfully")

	// Set context value for repository filtering based on addAll flag
	// This ensures GetRepositoryState respects the addAll flag when filtering new files
	ctx = context.WithValue(ctx, repository.IncludeNewFilesKey, useAllFiles)

	// Get repository state after staging
	state, err := s.gitRepo.GetRepositoryState(ctx)
	if err != nil {
		return fmt.Errorf("failed to get repository state: %w", err)
	}

	// Handle empty repository state
	if state.IsEmpty() {
		confirm, err := s.prompter.PromptEmptyCommit(ctx)
		if err != nil {
			// User cancelled - restore state (defer will handle it)
			return fmt.Errorf("failed to prompt for empty commit: %w", err)
		}
		if !confirm {
			// User declined empty commit - restore state (defer will handle it)
			return utils.ErrNoChanges
		}
		ctx = context.WithValue(ctx, repository.AllowEmptyKey, true)
	}

	// Determine if AI should be used
	useAI := false
	if s.options == nil || !s.options.SkipAI {
		// Calculate token count using the selected provider's estimator
		providerName := s.resolveProviderName()
		tokenCalc := tokenization.NewTokenCalculator(providerName)
		tokenCount, err := tokenCalc.CalculateForRepositoryState(state)
		if err != nil {
			utils.Logger.Debug().Err(err).Msg("Failed to calculate tokens")
		}
		// Prompt for AI usage
		useAI, err = s.prompter.PromptAIUsage(ctx, tokenCount)
		if err != nil {
			// User cancelled - restore state (defer will handle it)
			return fmt.Errorf("failed to prompt for AI usage: %w", err)
		}
	}

	var message *model.CommitMessage
	if useAI {
		if prompt.RepositoryStateContainsSecrets(state) {
			fmt.Println("Warning: possible secrets detected in diffs; recognized values are redacted before sending to the AI provider (best effort).")
		}
		// Try AI generation
		var committed bool
		message, committed, err = s.generateWithAI(ctx, state)
		if committed {
			restoreOnExit = false
			return nil
		}
		if err != nil {
			if isCancelled(ctx, err) {
				return err
			}
			utils.Logger.Debug().Err(err).Msg("AI generation failed, falling back to manual input")
			fmt.Printf("Error: %v\n", err)
			fmt.Println("Falling back to manual input...")
			// Fall through to manual input
			useAI = false
		}
	}

	if !useAI {
		// Prompt for commit message components manually
		message, err = s.promptCommitMessage(ctx, nil)
		if err != nil {
			// User cancelled - restore state (defer will handle it)
			return fmt.Errorf("failed to prompt for commit message: %w", err)
		}
	}

	// Validate message
	valid, validationErrors := s.validator.Validate(message)
	if !valid {
		fmt.Println("\nValidation errors:")
		for _, e := range validationErrors {
			fmt.Printf("  - %s: %s\n", e.Field, e.Message)
		}
		confirm, err := s.prompter.PromptConfirm(ctx, "Continue anyway?", false)
		if err != nil {
			return fmt.Errorf("failed to prompt for confirmation: %w", err)
		}
		if !confirm {
			// User declined - restore state (defer will handle it)
			return utils.ErrInvalidFormat
		}
	}

	// Display formatted message for review
	formatted := ui.DisplayCommitMessage(message)
	fmt.Println("\n--- Commit Message ---")
	fmt.Println(formatted)
	fmt.Println("---")

	// Confirm before committing
	confirm, err := s.prompter.PromptConfirm(ctx, "Create commit with this message?", true)
	if err != nil {
		// User cancelled - restore state (defer will handle it)
		return fmt.Errorf("failed to prompt for confirmation: %w", err)
	}
	if !confirm {
		// User cancelled - restore state (defer will handle it)
		return fmt.Errorf("commit cancelled by user")
	}

	// Create commit
	if err := s.commit(ctx, message); err != nil {
		// Commit failed - restore state (defer will handle it)
		return fmt.Errorf("failed to create commit: %w", err)
	}

	// Commit succeeded - do NOT restore state
	restoreOnExit = false
	return nil
}

// isCancelled reports whether the user, rather than a failure, ended an operation.
// A provider timeout is a failure.
func isCancelled(ctx context.Context, err error) bool {
	return ctx.Err() != nil || errors.Is(err, utils.ErrUserCancelled)
}

// commit creates the commit and reports success to the user. After a failure it records
// the staged content again, because commit hooks may have staged files.
func (s *CommitService) commit(ctx context.Context, message *model.CommitMessage) error {
	message.Signoff = s.options == nil || !s.options.NoSignoff
	commitErr := s.gitRepo.CreateCommit(ctx, message)
	if commitErr == nil {
		utils.Logger.Debug().Msg("Commit created successfully")
		fmt.Println("✓ Commit created successfully")
		return nil
	}

	fingerprintCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), restoreTimeout)
	defer cancel()
	fingerprint, err := s.gitRepo.StagingFingerprint(fingerprintCtx)
	if err != nil {
		utils.Logger.Debug().Err(err).Msg("Failed to capture staging state after commit failure")
		return commitErr
	}
	s.stagedFingerprint = fingerprint
	return commitErr
}

// restoreStagingState restores the staging state to pre-CLI state
func (s *CommitService) restoreStagingState(ctx context.Context, preCLIState *model.StagingState) error {
	interrupted := ctx.Err() != nil
	ctx = context.WithoutCancel(ctx)
	if interrupted {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, restoreTimeout)
		defer cancel()
	}
	if err := s.gitRepo.RestoreStagingState(ctx, preCLIState, s.stagedFingerprint); err != nil {
		return fmt.Errorf("staging state was not restored: %w", err)
	}
	utils.Logger.Debug().Msg("Staging state restored")
	return nil
}

// promptCommitMessage prompts the user for all commit message components
// If prefilled is not nil, the fields will be pre-filled with values from prefilled
func (s *CommitService) promptCommitMessage(ctx context.Context, prefilled *ui.PrefilledCommitMessage) (*model.CommitMessage, error) {
	message := &model.CommitMessage{}

	// Prompt for type
	defaultType := ""
	if prefilled != nil && prefilled.Type != "" {
		defaultType = prefilled.Type
	}
	commitType, err := s.prompter.PromptCommitTypeWithPreselection(ctx, defaultType)
	if err != nil {
		return nil, fmt.Errorf("failed to prompt for type: %w", err)
	}
	message.Type = commitType

	// Prompt for scope
	defaultScope := ""
	if prefilled != nil {
		defaultScope = prefilled.Scope
	}
	scope, err := s.prompter.PromptScopeWithDefault(ctx, defaultScope)
	if err != nil {
		return nil, fmt.Errorf("failed to prompt for scope: %w", err)
	}
	message.Scope = scope

	// Prompt for subject (required, with validation)
	defaultSubject := ""
	if prefilled != nil && prefilled.Subject != "" {
		defaultSubject = prefilled.Subject
	}
	subject, err := s.prompter.PromptSubjectWithDefault(ctx, defaultSubject)
	if err != nil {
		return nil, fmt.Errorf("failed to prompt for subject: %w", err)
	}
	message.Subject = subject

	// Prompt for body
	defaultBody := ""
	if prefilled != nil {
		defaultBody = prefilled.Body
	}
	body, err := s.prompter.PromptBodyWithDefault(ctx, defaultBody)
	if err != nil {
		return nil, fmt.Errorf("failed to prompt for body: %w", err)
	}
	message.Body = body

	// Prompt for footer
	defaultFooter := ""
	if prefilled != nil {
		defaultFooter = prefilled.Footer
	}
	footer, err := s.prompter.PromptFooterWithDefault(ctx, defaultFooter)
	if err != nil {
		return nil, fmt.Errorf("failed to prompt for footer: %w", err)
	}
	message.Footer = footer

	return message, nil
}

// generateWithAI generates a commit message using AI.
// committed is true when the user accepted the message and the commit already exists.
// This is the public entry point that calls the internal implementation with retry limit
func (s *CommitService) generateWithAI(ctx context.Context, repoState *model.RepositoryState) (message *model.CommitMessage, committed bool, err error) {
	return s.generateWithAIWithRetry(ctx, repoState, 0)
}

// generateWithAIWithRetry generates a commit message using AI with retry limit tracking
func (s *CommitService) generateWithAIWithRetry(ctx context.Context, repoState *model.RepositoryState, retryCount int) (message *model.CommitMessage, committed bool, err error) {
	// Prevent infinite recursion
	const maxRetries = 3
	if retryCount >= maxRetries {
		fmt.Println("Maximum retry limit reached. Falling back to manual input...")
		return s.promptUncommitted(ctx, nil)
	}
	providerName := s.resolveProviderName()

	providerConfig, err := s.config.GetProviderConfig(providerName)
	if err != nil {
		return nil, false, fmt.Errorf("%w: %w", utils.ErrAIProviderUnavailable, err)
	}

	aiProvider, err := s.providerFor(providerName, providerConfig)
	if err != nil {
		return nil, false, err
	}

	timeout := providerConfig.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	aiCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Generate commit message
	aiMessage, err := aiProvider.GenerateCommitMessage(aiCtx, repoState)
	if err != nil {
		// Preserve the error chain so callers can detect context cancellation
		// or provider-unavailable via errors.Is
		if errors.Is(err, utils.ErrAIProviderUnavailable) {
			return nil, false, err
		}
		return nil, false, fmt.Errorf("%w: %w", utils.ErrAIProviderUnavailable, err)
	}

	// Parse AI message into CommitMessage structure
	message, err = s.parseAIMessage(aiMessage)
	if err != nil {
		utils.Logger.Debug().Err(err).Msg("Failed to parse AI message")
		fmt.Println("Failed to parse AI-generated message. Falling back to manual input...")
		return s.promptUncommitted(ctx, nil)
	}

	// Validate AI-generated message
	valid, validationErrors := s.validator.Validate(message)
	if !valid {
		// Show validation errors
		var errorMessages []string
		for _, ve := range validationErrors {
			errorMessages = append(errorMessages, fmt.Sprintf("%s: %s", ve.Field, ve.Message))
		}

		// Prompt user to edit or use with warning
		edit, err := s.prompter.PromptAIMessageEdit(ctx, errorMessages)
		if err != nil {
			return nil, false, fmt.Errorf("failed to prompt for edit: %w", err)
		}

		if edit {
			// User wants to edit - fall back to manual input
			return s.promptUncommitted(ctx, nil)
		}
		// User wants to use as-is with warning
		fmt.Println("Warning: Using message that does not fully conform to Conventional Commits format")
	}

	// Show AI message and get user acceptance with three options
	acceptance, err := s.prompter.PromptAIMessageAcceptanceOptions(ctx, ui.DisplayCommitMessage(message))
	if err != nil {
		return nil, false, fmt.Errorf("failed to prompt for acceptance: %w", err)
	}

	switch acceptance {
	case ui.AcceptAndCommit:
		// Create commit immediately
		if err := s.commit(ctx, message); err != nil {
			// Commit failed - handle failure with retry/edit/cancel options
			return s.handleCommitFailure(ctx, message, err)
		}

		return message, true, nil

	case ui.AcceptAndEdit:
		// User wants to edit - pre-fill prompts with the AI message
		prefilled := s.commitMessageToPrefilled(message)
		commitMsg, err := s.promptCommitMessage(ctx, &prefilled)
		if err != nil {
			// Handle cancellation (restore staging state)
			return nil, false, fmt.Errorf("failed to prompt for commit message: %w", err)
		}

		// Create commit
		if err := s.commit(ctx, commitMsg); err != nil {
			return s.handleCommitFailure(ctx, commitMsg, err)
		}

		return commitMsg, true, nil

	case ui.Reject:
		// User rejected - prompt for choice: new AI or manual input
		useNewAI, err := s.prompter.PromptRejectChoice(ctx)
		if err != nil {
			return nil, false, fmt.Errorf("failed to prompt for reject choice: %w", err)
		}

		if useNewAI {
			// Generate new AI message (recursive call with incremented retry count)
			newMessage, committed, err := s.generateWithAIWithRetry(ctx, repoState, retryCount+1)
			if err != nil && !isCancelled(ctx, err) {
				// AI generation failed - fall back to manual input with error message
				fmt.Printf("Error generating new AI message: %v\n", err)
				fmt.Println("Falling back to manual input...")
				return s.promptUncommitted(ctx, nil)
			}
			return newMessage, committed, err
		} else {
			// Fall back to manual input with empty fields
			return s.promptUncommitted(ctx, nil)
		}

	default:
		// Should not happen, but handle gracefully
		return nil, false, fmt.Errorf("unknown acceptance option: %v", acceptance)
	}
}

// promptUncommitted prompts for a message that still has to be committed.
func (s *CommitService) promptUncommitted(ctx context.Context, prefilled *ui.PrefilledCommitMessage) (message *model.CommitMessage, committed bool, err error) {
	message, err = s.promptCommitMessage(ctx, prefilled)
	return message, false, err
}

// handleCommitFailure handles commit failure after AcceptAndCommit by prompting user for retry/edit/cancel
func (s *CommitService) handleCommitFailure(ctx context.Context, failed *model.CommitMessage, commitErr error) (message *model.CommitMessage, committed bool, err error) {
	return s.handleCommitFailureWithRetry(ctx, failed, commitErr, 0)
}

func (s *CommitService) handleCommitFailureWithRetry(ctx context.Context, failed *model.CommitMessage, commitErr error, retryCount int) (message *model.CommitMessage, committed bool, err error) {
	if isCancelled(ctx, commitErr) {
		return nil, false, commitErr
	}
	const maxCommitRetries = 3
	if retryCount >= maxCommitRetries {
		return nil, false, fmt.Errorf("commit failed after %d retries: %w", maxCommitRetries, commitErr)
	}

	// Display error message
	fmt.Printf("\nError creating commit: %s\n", repository.FormatErrorForDisplay(commitErr))

	// Prompt for retry/edit/cancel
	choice, err := s.prompter.PromptCommitFailureChoice(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("failed to prompt for commit failure choice: %w", err)
	}

	switch choice {
	case ui.RetryCommit:
		// Retry commit with same message
		if err := s.commit(ctx, failed); err != nil {
			return s.handleCommitFailureWithRetry(ctx, failed, err, retryCount+1)
		}
		return failed, true, nil

	case ui.EditMessage:
		// Fall back to accept and edit flow - convert CommitMessage to PrefilledCommitMessage
		prefilled := s.commitMessageToPrefilled(failed)
		return s.promptUncommitted(ctx, &prefilled)

	case ui.CancelCommit:
		// User cancelled - return error to trigger staging state restoration
		return nil, false, fmt.Errorf("commit failed: %w", utils.ErrUserCancelled)

	default:
		// Should not happen
		return nil, false, fmt.Errorf("unknown commit failure choice: %v", choice)
	}
}

// commitMessageToPrefilled converts a CommitMessage to PrefilledCommitMessage
func (s *CommitService) commitMessageToPrefilled(msg *model.CommitMessage) ui.PrefilledCommitMessage {
	return ui.PrefilledCommitMessage{
		Type:    msg.Type,
		Scope:   msg.Scope,
		Subject: msg.Subject,
		Body:    msg.Body,
		Footer:  msg.Footer,
	}
}

// parseAIMessage attempts to parse an AI-generated message into CommitMessage structure
func (s *CommitService) parseAIMessage(aiMessage string) (*model.CommitMessage, error) {
	message := &model.CommitMessage{
		Signoff: true, // Default
	}

	lines := strings.Split(strings.TrimSpace(aiMessage), "\n")
	if len(lines) == 0 {
		return nil, fmt.Errorf("empty message")
	}

	// Parse header (first line): type(scope): subject
	header := lines[0]
	parts := strings.SplitN(header, ":", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid header format")
	}

	typeScope := strings.TrimSpace(parts[0])
	message.Subject = strings.TrimSpace(parts[1])

	// Parse type and scope
	if strings.Contains(typeScope, "(") && strings.Contains(typeScope, ")") {
		openIdx := strings.Index(typeScope, "(")
		closeIdx := strings.Index(typeScope, ")")
		message.Type = strings.TrimSpace(typeScope[:openIdx])
		message.Scope = strings.TrimSpace(typeScope[openIdx+1 : closeIdx])
	} else {
		message.Type = strings.TrimSpace(typeScope)
	}

	// Parse body and footer (if present)
	if len(lines) > 1 {
		var bodyLines []string
		var footerLines []string
		inFooter := false

		for i := 1; i < len(lines); i++ {
			line := lines[i]
			if line == "" {
				if len(bodyLines) > 0 {
					inFooter = true
				}
				continue
			}
			if inFooter {
				footerLines = append(footerLines, line)
			} else {
				bodyLines = append(bodyLines, line)
			}
		}

		if len(bodyLines) > 0 {
			message.Body = strings.Join(bodyLines, "\n")
		}
		if len(footerLines) > 0 {
			message.Footer = strings.Join(footerLines, "\n")
		}
	}

	return message, nil
}
