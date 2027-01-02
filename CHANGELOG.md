# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [3.0.4](https://github.com/golgoth31/gitcomm/compare/v3.0.3...v3.0.4) (2027-01-02)


### Bug Fixes

* **deps:** update module github.com/rs/zerolog to v1.36.0 ([#71](https://github.com/golgoth31/gitcomm/issues/71)) ([8f3a18a](https://github.com/golgoth31/gitcomm/commit/8f3a18aade03b2a1b9a7ffc66d922c0306f9749b))

## [3.0.3](https://github.com/golgoth31/gitcomm/compare/v3.0.2...v3.0.3) (2026-12-31)


### Bug Fixes

* **deps:** update module github.com/openai/openai-go/v4 to v4.17.0 ([#69](https://github.com/golgoth31/gitcomm/issues/69)) ([a753ccc](https://github.com/golgoth31/gitcomm/commit/a753ccc66a0fc4fe5607980ced61689fa4747cb7))

## [3.0.2](https://github.com/golgoth31/gitcomm/compare/v3.0.1...v3.0.2) (2026-12-30)


### Bug Fixes

* **deps:** update module charm.land/lipgloss/v2 to v2.1.2 ([#60](https://github.com/golgoth31/gitcomm/issues/60)) ([c1e2111](https://github.com/golgoth31/gitcomm/commit/c1e2111b3764bdfa0dd2d151ff7f87f8f3b8453c))
* honor empty commit confirmation ([#58](https://github.com/golgoth31/gitcomm/issues/58)) ([5c6b88a](https://github.com/golgoth31/gitcomm/commit/5c6b88ae40e591676d7addaf1ec0d004f19bb6ae))

## [3.0.1](https://github.com/golgoth31/gitcomm/compare/v3.0.0...v3.0.1) (2026-12-28)


### Bug Fixes

* **deps:** update module go.yaml.in/yaml/v3 to v3.0.6 ([#50](https://github.com/golgoth31/gitcomm/issues/50)) ([303a2a6](https://github.com/golgoth31/gitcomm/commit/303a2a683b6466eb24d36db9eaa3896e0b8fd309))
* **deps:** update module go.yaml.in/yaml/v3 to v4 ([#51](https://github.com/golgoth31/gitcomm/issues/51)) ([546ba31](https://github.com/golgoth31/gitcomm/commit/546ba31cc275794c61aca33b41f4315f8f1ac34d))

## [3.0.0](https://github.com/golgoth31/gitcomm/compare/v2.5.0...v3.0.0) (2026-12-28)


### ⚠ BREAKING CHANGES

* **security:** ANTHROPIC_BASE_URL and OPENAI_BASE_URL are ignored; set endpoint instead. Invalid timeout, max_tokens and placeholder values are fatal. Cancelling exits with code 130.

### Bug Fixes

* **deps:** update module charm.land/lipgloss/v2 to v2.1.1 ([#31](https://github.com/golgoth31/gitcomm/issues/31)) ([bee04c9](https://github.com/golgoth31/gitcomm/commit/bee04c95f334028df87ba34ce9d53ff85ee291f4))
* **deps:** update module github.com/anthropics/anthropic-sdk-go to v1.84.0 ([#27](https://github.com/golgoth31/gitcomm/issues/27)) ([aad2b4c](https://github.com/golgoth31/gitcomm/commit/aad2b4c2638390d9e66b54cc4c3ecb240d3cc9d6))
* **deps:** update module github.com/anthropics/anthropic-sdk-go to v2 ([#29](https://github.com/golgoth31/gitcomm/issues/29)) ([4afab7f](https://github.com/golgoth31/gitcomm/commit/4afab7fda6ac06c29fe7f38cc6998c7d4da0c357))
* **deps:** update module github.com/anthropics/anthropic-sdk-go to v2 ([#34](https://github.com/golgoth31/gitcomm/issues/34)) ([9727f55](https://github.com/golgoth31/gitcomm/commit/9727f55e70ef7d038dd08e959b96159366fd18c4))
* **deps:** update module github.com/go-git/gcfg/v2 to v2.0.3 ([#32](https://github.com/golgoth31/gitcomm/issues/32)) ([98b3fc6](https://github.com/golgoth31/gitcomm/commit/98b3fc6e780153999597c8649149b5d777333276))
* **deps:** update module github.com/openai/openai-go/v3 to v3.90.0 ([#28](https://github.com/golgoth31/gitcomm/issues/28)) ([f0f7649](https://github.com/golgoth31/gitcomm/commit/f0f764995c93a2359a76dadf6ada1ed5f3816371))
* **deps:** update module github.com/openai/openai-go/v3 to v4 ([#33](https://github.com/golgoth31/gitcomm/issues/33)) ([dfccd6a](https://github.com/golgoth31/gitcomm/commit/dfccd6a1a7753680d92694c04c6aada684a34fac))
* **deps:** update module github.com/openai/openai-go/v3 to v4 ([#35](https://github.com/golgoth31/gitcomm/issues/35)) ([9752bba](https://github.com/golgoth31/gitcomm/commit/9752bba02ae93155224c5e0cf145f7b20b6c97b1))
* **security:** close gaps left by the hardening change ([#46](https://github.com/golgoth31/gitcomm/issues/46)) ([5e289d4](https://github.com/golgoth31/gitcomm/commit/5e289d4a97c795b837cd519cbe7115a669cf54e0))
* **security:** harden config, git operations, and AI providers ([#36](https://github.com/golgoth31/gitcomm/issues/36)) ([76499c0](https://github.com/golgoth31/gitcomm/commit/76499c053c2796ac69abb92918ed5c13b96470bd))
* **security:** redact secrets in hunk headers ([#54](https://github.com/golgoth31/gitcomm/issues/54)) ([62ff34a](https://github.com/golgoth31/gitcomm/commit/62ff34a1b2fa8e7dd0e99a72e1ed20ff4f4a2803))
* **security:** redact sensitive lines unless known to be harmless ([#52](https://github.com/golgoth31/gitcomm/issues/52)) ([0f27045](https://github.com/golgoth31/gitcomm/commit/0f270454503ab37020d28e3a53f9233275688e9c))

## 3.0.0 upgrade notes

### Breaking
- Configuration errors are fatal: invalid YAML, placeholders, `timeout` or `max_tokens`, and a config file that group or others can access (fix with `chmod 600`)
- Custom AI endpoints must use HTTPS, except for loopback addresses. `ANTHROPIC_BASE_URL` and `OPENAI_BASE_URL` are ignored; set `endpoint` instead
- Commits are signed only when `commit.gpgsign` is true. GitComm prints a notice when an SSH signing key is configured but the setting is unset
- A signing failure aborts the commit instead of creating an unsigned one
- Cancelling with Ctrl+C or SIGTERM exits with code 130

### Security
- Secret redaction covers JSON, bearer and basic headers, quoted values with spaces, prefixed names such as `AWS_SECRET_ACCESS_KEY`, URL credentials, truncated private keys and more token formats
- File paths are redacted, and paths and diffs are fenced in markers that repository content cannot forge
- AI requests are never redirected to another host or from HTTPS to HTTP, for every provider

### Fixed
- Ctrl+C and SIGTERM exit during an AI request and at every prompt, instead of continuing with manual input or a default answer
- Cancelling restores the exact staging state, including partially staged files, renames and intent-to-add files, and reports a failed restore
- Accepting a regenerated AI message no longer asks for a second commit
- Placeholders inside a longer value, such as `https://${HOST}/v1`, and unset variables in comments work again
- Files added with `git add -N` and type changes (such as file to symlink) are staged
- Files with special characters in their name have their diff sent to the AI provider
- AI responses cut off by `max_tokens` are rejected instead of being offered as complete
- Declining the long body warning returns to the editor instead of discarding the body
- Errors from git at startup and while staging include git's own message

## 2.5.0 and earlier

### Added
- **Explicit Commit Error Messages**: Git operation failures now display explicit error details instead of generic messages
  - `ErrGitCommandFailed` now shows git stderr when available, or a generic hint when stderr is empty
  - New `FormatErrorForDisplay` formatter: truncates stderr at 1500 chars with "… (N additional characters)" suffix
  - Format: `git [command] failed (exit [code]). Details: [stderr or hint]`
  - Applied at: repository init failure (root.go), commit workflow failure (root.go), AcceptAndCommit retry (commit_service.go)
- **Environment Variable Placeholder Substitution**: Config files can now contain placeholders in the form `${ENV_VAR_NAME}` which are automatically replaced with values from environment variables during config loading
  - Placeholders are processed before YAML parsing, ensuring clean config structure
  - Invalid placeholder syntax (spaces, nested placeholders, multiline) causes immediate exit with clear error messages
  - Missing environment variables cause immediate exit with error listing all missing variables
  - Empty string values from environment variables are treated as valid substitutions
  - Placeholders in YAML comments are ignored (comments preserved unchanged)
  - All placeholders in YAML string values are processed (no escape mechanism for literal placeholders)
  - Maintains full backward compatibility with config files that don't use placeholders
- **Config File Auto-Creation**: Configuration file (`~/.gitcomm/config.yaml`) is now automatically created if it doesn't exist when loading configuration
  - Empty config file (0 bytes) is created with secure permissions (0600)
  - Parent directories are automatically created recursively with default permissions (0755)
  - Works with both default path (`~/.gitcomm/config.yaml`) and custom paths specified via `--config` flag
  - Clear error messages for permission and disk space issues
  - Race condition handling for concurrent file creation attempts
  - Debug logging when file is created (only when file is actually created, not when it already exists)

### Changed
- **Replace Go-Git Library with External Git CLI**: Migrated all git operations from `go-git` library to external `git` CLI commands via `os/exec`
  - All repository operations (`GetRepositoryState`, `CreateCommit`, `StageAllFiles`, `CaptureStagingState`, `StageModifiedFiles`, `StageAllFilesIncludingUntracked`, `UnstageFiles`) now use external `git` commands
  - Git version >= 2.34.0 enforced at initialization (required for SSH commit signing support)
  - SSH commit signing delegated to git CLI (supports ssh-agent and SSH_ASKPASS for passphrase-protected keys)
  - Categorized error handling: `ErrGitNotFound`, `ErrGitVersionTooOld`, `ErrGitPermissionDenied`, `ErrGitSigningFailed`, `ErrGitFileNotFound`, `ErrGitCommandFailed`
  - All git command executions logged with command, arguments, exit code, and duration (FR-018)
  - Removed dependencies: `go-git/go-git/v5`, `hiddeco/sshsig`, `sergi/go-diff`, `golang.org/x/crypto`
  - Retained dependency: `go-git/gcfg/v2` (git config INI parsing)
  - `GitRepository` interface unchanged -- fully backward compatible
- **CLI Prompts Migration to Huh Library**: All CLI prompts have been migrated from custom Bubble Tea implementations to the `huh` library
  - All prompts now use `huh` library (`github.com/charmbracelet/huh`) for consistent, modern UI
  - Prompts render inline (no alt screen mode) - terminal history remains visible throughout interactions
  - Post-validation display: After each prompt is validated, it's replaced with a summary line: `✓ <title>: <value>` with green checkmark
  - All prompt function signatures remain unchanged (backward compatible)
  - Removed old custom Bubble Tea models: `TextInputModel`, `MultilineInputModel`, `YesNoChoiceModel`, `SelectListModel`
  - Enhanced integration tests for inline rendering and post-validation display

### Added
- **Diff Computation for Staged Files**: GetRepositoryState now computes unified diffs (patch format) for all staged files
  - Provides AI models with actual code changes for more accurate commit message generation
  - Optimized for token usage: 0 context lines, 5000 character limit per file (shows metadata for larger files)
  - Handles edge cases: binary files (empty diff), unmerged files (attempts diff, fallback to empty), empty repository (treats as new files)
  - Errors are logged but don't stop processing (graceful degradation)
  - Unstaged files always have empty diff field (only staged files include diff content)
- **AI Message Acceptance Options**: Enhanced AI message acceptance workflow with three distinct options
  - **Accept and commit directly**: Commit immediately with AI-generated message (fastest path for satisfied users)
  - **Accept and edit**: Pre-fill all commit message fields (type, scope, subject, body, footer) with AI values for quick editing
  - **Reject**: Generate a new AI message or proceed with manual input
  - Pre-filling support: Commit type automatically selected in interactive list, all text fields pre-populated
  - Error recovery: If commit fails after "accept and commit directly", user can retry, edit, or cancel
  - Retry limit: Maximum 3 retries when generating new AI messages after rejection (prevents infinite loops)
  - Graceful fallback: If AI generation fails after rejection, automatically falls back to manual input with error message
- **Git Configuration Integration**: GitComm now automatically extracts and uses git configuration from `.git/config` and `~/.gitconfig` files before initializing git objects
  - Uses `user.name` and `user.email` from git config for commit author (with local config taking precedence over global)
  - Falls back to defaults ("gitcomm <gitcomm@local>") when git config is not available
  - Silently ignores missing or unreadable config files with debug logging
- **SSH Commit Signing**: Automatic SSH commit signing when configured in git config
  - Supports SSH signing via `gpg.format = ssh` and `user.signingkey` configuration
  - Signs commits by default when SSH signing is configured (unless `commit.gpgsign = false`)
  - Handles signing failures gracefully by creating unsigned commits and logging errors
  - New `--no-sign` CLI flag to disable commit signing regardless of git config
- **Debug Logging for Config**: Debug messages are logged when config files are missing, unreadable, or when signing configuration is unavailable

### Fixed
- **CLI hang on Ctrl+C**: Fixed issue where CLI would hang indefinitely when Ctrl+C was pressed during state restoration. CLI now exits within 5 seconds with a 3-second timeout for restoration operations.

### Added
- Initial implementation of git commit message automation CLI
- Manual commit message creation with interactive prompts
- AI-assisted commit message generation (OpenAI, Anthropic, Mistral, local models)
- Token calculation for AI providers
- Conventional Commits format validation
- CLI options: auto-stage (`-a`), no-signoff (`-s`), provider selection
- Configuration file support for AI provider credentials
- Error handling with graceful fallback to manual input
- Integration with go-git for repository operations
- **Auto-staging of modified files on CLI launch**
- **State restoration on cancellation or error**
- **Signal handling for graceful interruption (Ctrl+C, SIGTERM)**
- **Debug logging with `-d`/`--debug` flag (raw text format, no timestamps)**
- **Interactive commit type selection with visual feedback (checkmarks, highlighting, arrow key navigation, letter-based navigation)**
- **Commit type selection confirmation display showing chosen type before next prompt**
- **Multiline input for body and footer fields with double-Enter completion and blank line preservation**
- **Mistral AI provider support**: Added Mistral as a new AI provider option for commit message generation
- **Official SDK integration**: Replaced custom HTTP clients with official Go SDKs for OpenAI, Anthropic, and Mistral providers, improving reliability and maintainability
- **OpenAI SDK v3 upgrade**: Upgraded OpenAI provider from SDK v1 to SDK v3 (`github.com/openai/openai-go/v3`) while maintaining 100% backward compatibility
- **OpenAI Responses API migration**: Migrated OpenAI provider from Chat Completions API to Responses API (`/v1/responses`) while maintaining 100% backward compatibility with existing configurations and user experience
- **Unified AI provider prompts**: All AI providers (OpenAI, Anthropic, Mistral, local) now use identical system and user messages with validation rules extracted dynamically from MessageValidator, ensuring consistent commit message generation and validation compliance across all providers

### Features
- Interactive prompts for commit type, scope, subject, body, footer
- AI message generation with format validation
- Edit or use-with-warning options for invalid AI messages
- Empty commit confirmation
- Auto-staging of files (modified files always, untracked with `-a` flag)
- Signoff control
- **Automatic staging state capture and restoration**
- **Graceful interruption handling with state cleanup**
- **Debug logging mode for troubleshooting (silent by default)**

## [0.1.0] - 2025-01-27

### Added
- Initial release
- Core functionality for manual and AI-assisted commit message creation
