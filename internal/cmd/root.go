/*
Copyright © 2025 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/golgoth31/gitcomm/internal/config"
	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/repository"
	"github.com/golgoth31/gitcomm/internal/service"
	"github.com/golgoth31/gitcomm/internal/utils"
	"github.com/spf13/cobra"
)

var (
	debug      bool
	addAll     bool
	noSignoff  bool
	noSign     bool
	noRTK      bool
	provider   string
	skipAI     bool
	configPath string
)

var rootCmd = &cobra.Command{
	Use:   "gitcomm",
	Short: "Automate git commit message creation with Conventional Commits",
	Long: `gitcomm is a CLI tool that helps you create properly formatted
commit messages following the Conventional Commits specification.
It supports both manual input and AI-assisted generation.

Examples:
  # Create commit with manual input
  gitcomm

  # Auto-stage files and create commit
  gitcomm -a

  # Create commit without signoff
  gitcomm -s

  # Use AI to generate commit message
  gitcomm --provider openai

  # Skip AI and use manual input
  gitcomm --skip-ai

For more information, visit: https://github.com/golgoth31/gitcomm`,
	Run: runCommand,
}

const exitCancelled = 130

func runCommand(_ *cobra.Command, _ []string) {
	utils.InitLogger(debug)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx)
	stop()

	code := exitCode(err)
	switch {
	case errors.Is(err, utils.ErrNoChanges):
		fmt.Println("No changes to commit.")
	case code == exitCancelled:
		fmt.Fprintln(os.Stderr, "Cancelled.")
	case err != nil:
		fmt.Fprintf(os.Stderr, "Error: %s\n", repository.FormatErrorForDisplay(err))
	}
	os.Exit(code)
}

// exitCode maps the outcome of run to the process exit code.
func exitCode(err error) int {
	switch {
	case err == nil, errors.Is(err, utils.ErrNoChanges):
		return 0
	case errors.Is(err, utils.ErrUserCancelled), errors.Is(err, context.Canceled):
		return exitCancelled
	default:
		return 1
	}
}

func run(ctx context.Context) error {

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	gitRepo, err := repository.NewGitRepository("", noSign, noRTK)
	if err != nil {
		return fmt.Errorf("failed to initialize git repository: %w", err)
	}

	if gitRepo.UsesRTK() {
		fmt.Fprintln(os.Stderr, "Using rtk as git proxy")
	} else {
		fmt.Fprintln(os.Stderr, "Using git directly")
	}

	if hint := gitRepo.SigningHint(); hint != "" {
		fmt.Fprintln(os.Stderr, hint)
	}

	options := &model.CommitOptions{
		AutoStage:  addAll,
		NoSignoff:  noSignoff,
		AIProvider: provider,
		SkipAI:     skipAI,
	}

	utils.Logger.Debug().
		Bool("auto_stage", options.AutoStage).
		Bool("no_signoff", options.NoSignoff).
		Bool("no_sign", noSign).
		Bool("no_rtk", noRTK).
		Bool("uses_rtk", gitRepo.UsesRTK()).
		Str("ai_provider", options.AIProvider).
		Bool("skip_ai", options.SkipAI).
		Msg("CLI options")

	return service.NewCommitService(gitRepo, options, cfg).CreateCommit(ctx)
}

func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().BoolVarP(&debug, "debug", "d", false, "Enable debug logging (raw text format, no timestamps)")
	rootCmd.Flags().BoolVarP(&addAll, "add-all", "a", false, "Automatically stage all unstaged files")
	rootCmd.Flags().BoolVarP(&noSignoff, "no-signoff", "s", false, "Disable commit signoff")
	rootCmd.Flags().BoolVar(&noSign, "no-sign", false, "Disable commit signing")
	rootCmd.Flags().BoolVar(&noRTK, "no-rtk", false, "Disable rtk proxy and use git directly")
	rootCmd.Flags().StringVar(&provider, "provider", "", "Override default AI provider")
	rootCmd.Flags().BoolVar(&skipAI, "skip-ai", false, "Skip AI generation and proceed directly to manual input")
	rootCmd.Flags().StringVar(&configPath, "config", "", "Path to configuration file (default: ~/.gitcomm/config.yaml)")
}
