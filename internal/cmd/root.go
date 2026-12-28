/*
Copyright © 2025 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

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

func runCommand(cmd *cobra.Command, args []string) {
	utils.InitLogger(debug)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigChan)

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to load configuration: %v\n", err)
		os.Exit(1)
	}

	gitRepo, err := repository.NewGitRepository("", noSign, noRTK)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to initialize git repository: %s\n", repository.FormatErrorForDisplay(err))
		os.Exit(1)
	}

	if gitRepo.UsesRTK() {
		fmt.Fprintln(os.Stderr, "Using rtk as git proxy")
	} else {
		fmt.Fprintln(os.Stderr, "Using git directly")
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

	restoreDone := make(chan struct{})
	commitService := service.NewCommitService(gitRepo, options, cfg)
	commitService.SetRestoreDoneChannel(restoreDone)

	go func() {
		sig := <-sigChan
		utils.Logger.Debug().Str("signal", sig.String()).Msg("Received interrupt signal")
		cancel()
	}()

	var commitErr error
	if err := commitService.CreateCommit(ctx); err != nil {
		commitErr = err
	}

	if ctx.Err() == context.Canceled {
		utils.Logger.Debug().Msg("Workflow cancelled by signal - waiting for restoration")

		select {
		case <-restoreDone:
			utils.Logger.Debug().Msg("Restoration completed")
		case <-time.After(5 * time.Second):
			utils.Logger.Debug().Msg("Overall timeout exceeded - exiting")
			fmt.Printf("Warning: Restoration did not complete in time.\n")
		}

		os.Exit(130)
	}

	if commitErr != nil {
		if commitErr == utils.ErrNoChanges {
			fmt.Println("No changes to commit.")
			return
		}
		fmt.Fprintf(os.Stderr, "Error: commit failed: %s\n", repository.FormatErrorForDisplay(commitErr))
		os.Exit(1)
	}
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
