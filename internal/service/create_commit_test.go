package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golgoth31/gitcomm/internal/config"
	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/repository"
	"github.com/golgoth31/gitcomm/internal/ui"
	"github.com/golgoth31/gitcomm/internal/utils"
)

// fakeRepo records commits and restores. Unused methods panic through the nil interface.
type fakeRepo struct {
	repository.GitRepository
	captures   int // staging states and fingerprints handed out
	empty      bool
	allowEmpty bool
	commits    []string
	commitErrs []error
	restored   int
	restoreErr error
	before     *model.StagingState
	staged     string
}

func (r *fakeRepo) CaptureStagingState(context.Context) (*model.StagingState, error) {
	r.captures++
	return &model.StagingState{Fingerprint: strconv.Itoa(r.captures)}, nil
}

func (r *fakeRepo) StagingFingerprint(context.Context) (string, error) {
	r.captures++
	return strconv.Itoa(r.captures), nil
}

func (r *fakeRepo) StageModifiedFiles(context.Context) (*model.AutoStagingResult, error) {
	return &model.AutoStagingResult{Success: true}, nil
}

func (r *fakeRepo) GetRepositoryState(context.Context) (*model.RepositoryState, error) {
	if r.empty {
		return &model.RepositoryState{}, nil
	}
	return &model.RepositoryState{StagedFiles: []model.FileChange{{Path: "a.go", Status: "modified", Diff: "+x"}}}, nil
}

func (r *fakeRepo) CreateCommit(ctx context.Context, message *model.CommitMessage) error {
	r.allowEmpty, _ = ctx.Value(repository.AllowEmptyKey).(bool)
	r.commits = append(r.commits, message.Subject)
	if len(r.commitErrs) > 0 {
		err := r.commitErrs[0]
		r.commitErrs = r.commitErrs[1:]
		return err
	}
	return nil
}

func (r *fakeRepo) RestoreStagingState(ctx context.Context, before *model.StagingState, staged string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	r.restored++
	r.before, r.staged = before, staged
	return r.restoreErr
}

// fakePrompter answers prompts from a script and fails the test on an unexpected prompt.
type fakePrompter struct {
	t       *testing.T
	answers map[string][]any
	asked   []string
}

func (p *fakePrompter) next(name string) (any, error) {
	p.asked = append(p.asked, name)
	queue := p.answers[name]
	if len(queue) == 0 {
		p.t.Errorf("unexpected prompt %q", name)
		return nil, utils.ErrUserCancelled
	}
	p.answers[name] = queue[1:]
	if err, ok := queue[0].(error); ok {
		return nil, err
	}
	return queue[0], nil
}

func answer[T any](p *fakePrompter, name string) (T, error) {
	var zero T
	value, err := p.next(name)
	if err != nil {
		return zero, err
	}
	return value.(T), nil
}

func (p *fakePrompter) PromptScopeWithDefault(context.Context, string) (string, error) {
	return answer[string](p, "scope")
}
func (p *fakePrompter) PromptSubjectWithDefault(context.Context, string) (string, error) {
	return answer[string](p, "subject")
}
func (p *fakePrompter) PromptBodyWithDefault(context.Context, string) (string, error) {
	return answer[string](p, "body")
}
func (p *fakePrompter) PromptFooterWithDefault(context.Context, string) (string, error) {
	return answer[string](p, "footer")
}
func (p *fakePrompter) PromptCommitTypeWithPreselection(context.Context, string) (string, error) {
	return answer[string](p, "type")
}
func (p *fakePrompter) PromptEmptyCommit(context.Context) (bool, error) {
	return answer[bool](p, "empty")
}
func (p *fakePrompter) PromptConfirm(context.Context, string, bool) (bool, error) {
	return answer[bool](p, "confirm")
}
func (p *fakePrompter) PromptAIUsage(context.Context, int) (bool, error) {
	return answer[bool](p, "use-ai")
}
func (p *fakePrompter) PromptAIMessageAcceptanceOptions(context.Context, string) (ui.AIMessageAcceptance, error) {
	return answer[ui.AIMessageAcceptance](p, "accept")
}
func (p *fakePrompter) PromptAIMessageEdit(context.Context, []string) (bool, error) {
	return answer[bool](p, "edit")
}
func (p *fakePrompter) PromptCommitFailureChoice(context.Context) (ui.CommitFailureChoice, error) {
	return answer[ui.CommitFailureChoice](p, "failure")
}
func (p *fakePrompter) PromptRejectChoice(context.Context) (bool, error) {
	return answer[bool](p, "new-ai")
}

func aiServer(t *testing.T, handler http.HandlerFunc) *config.Config {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &config.Config{AI: config.AIConfig{
		DefaultProvider: "local",
		Providers:       map[string]model.AIProviderConfig{"local": {Name: "local", Endpoint: server.URL, Timeout: 5 * time.Second}},
	}}
}

func respondWithMessage(w http.ResponseWriter, _ *http.Request) {
	_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"feat: from ai"}}]}`)
}

func manual(answers map[string][]any) map[string][]any {
	for name, value := range map[string]any{"type": "feat", "scope": "", "subject": "manual", "body": "", "footer": "", "confirm": true} {
		if _, ok := answers[name]; !ok {
			answers[name] = []any{value}
		}
	}
	return answers
}

func TestCreateCommit_Workflow(t *testing.T) {
	t.Parallel()
	failed := errors.New("hook failed")
	tests := []struct {
		name        string
		answers     map[string][]any
		commitErrs  []error
		wantCommits string
		wantErr     error
		wantRestore bool
	}{
		{"manual commit", manual(map[string][]any{"use-ai": {false}}), nil, "manual", nil, false},
		{"ai commit", map[string][]any{"use-ai": {true}, "accept": {ui.AcceptAndCommit}}, nil, "from ai", nil, false},
		{"regenerated ai message is committed once",
			map[string][]any{"use-ai": {true}, "accept": {ui.Reject, ui.AcceptAndCommit}, "new-ai": {true}}, nil, "from ai", nil, false},
		{"edited ai message",
			manual(map[string][]any{"use-ai": {true}, "accept": {ui.AcceptAndEdit}}), nil, "manual", nil, false},
		{"abort at ai usage", map[string][]any{"use-ai": {utils.ErrUserCancelled}}, nil, "", utils.ErrUserCancelled, true},
		{"abort at acceptance", map[string][]any{"use-ai": {true}, "accept": {utils.ErrUserCancelled}}, nil, "", utils.ErrUserCancelled, true},
		{"abort at second acceptance",
			map[string][]any{"use-ai": {true}, "accept": {ui.Reject, utils.ErrUserCancelled}, "new-ai": {true}}, nil, "", utils.ErrUserCancelled, true},
		{"abort at body",
			map[string][]any{"use-ai": {false}, "type": {"feat"}, "scope": {""}, "subject": {"x"}, "body": {utils.ErrUserCancelled}}, nil, "", utils.ErrUserCancelled, true},
		{"retry after commit failure",
			map[string][]any{"use-ai": {true}, "accept": {ui.AcceptAndCommit}, "failure": {ui.RetryCommit}}, []error{failed}, "from ai,from ai", nil, false},
		{"cancel after commit failure",
			map[string][]any{"use-ai": {true}, "accept": {ui.AcceptAndCommit}, "failure": {ui.CancelCommit}}, []error{failed}, "from ai", utils.ErrUserCancelled, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := &fakeRepo{commitErrs: tt.commitErrs}
			s := NewCommitService(repo, &model.CommitOptions{}, aiServer(t, respondWithMessage))
			s.prompter = &fakePrompter{t: t, answers: tt.answers}

			if err := s.CreateCommit(context.Background()); !errors.Is(err, tt.wantErr) {
				t.Errorf("CreateCommit() error = %v, want %v", err, tt.wantErr)
			}
			if got := strings.Join(repo.commits, ","); got != tt.wantCommits {
				t.Errorf("commits = %q, want %q", got, tt.wantCommits)
			}
			if (repo.restored == 1) != tt.wantRestore || repo.restored > 1 {
				t.Errorf("restored %d times, want restore: %v", repo.restored, tt.wantRestore)
			}
		})
	}
}

func TestCreateCommit_SignalDuringAIRequestRestoresAndExits(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg := aiServer(t, func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		cancel()
		<-r.Context().Done()
	})
	repo := &fakeRepo{}
	prompter := &fakePrompter{t: t, answers: map[string][]any{"use-ai": {true}}}
	s := NewCommitService(repo, &model.CommitOptions{}, cfg)
	s.prompter = prompter

	if err := s.CreateCommit(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("CreateCommit() error = %v, want context.Canceled", err)
	}
	if len(prompter.asked) != 1 {
		t.Errorf("prompts = %v, want only use-ai", prompter.asked)
	}
	if repo.restored != 1 || len(repo.commits) != 0 {
		t.Errorf("restored = %d, commits = %v", repo.restored, repo.commits)
	}
}

func TestCreateCommit_ProviderTimeoutFallsBackToManual(t *testing.T) {
	t.Parallel()
	cfg := aiServer(t, func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	})
	provider := cfg.AI.Providers["local"]
	provider.Timeout = 50 * time.Millisecond
	cfg.AI.Providers["local"] = provider
	repo := &fakeRepo{}
	s := NewCommitService(repo, &model.CommitOptions{}, cfg)
	s.prompter = &fakePrompter{t: t, answers: manual(map[string][]any{"use-ai": {true}})}

	if err := s.CreateCommit(context.Background()); err != nil {
		t.Fatalf("CreateCommit() error = %v", err)
	}
	if got := strings.Join(repo.commits, ","); got != "manual" {
		t.Errorf("commits = %q, want manual", got)
	}
}

func TestCreateCommit_ReportsFailedRestore(t *testing.T) {
	t.Parallel()
	restoreErr := errors.New("index locked")
	s := NewCommitService(&fakeRepo{restoreErr: restoreErr}, &model.CommitOptions{}, nil)
	s.prompter = &fakePrompter{t: t, answers: map[string][]any{"use-ai": {utils.ErrUserCancelled}}}

	err := s.CreateCommit(context.Background())
	if !errors.Is(err, restoreErr) || !errors.Is(err, utils.ErrUserCancelled) {
		t.Fatalf("CreateCommit() error = %v, want both the cancellation and the restore failure", err)
	}
}

func TestCreateCommit_RestoresFromStateAfterFailedCommit(t *testing.T) {
	t.Parallel()
	repo := &fakeRepo{commitErrs: []error{errors.New("hook failed")}}
	s := NewCommitService(repo, &model.CommitOptions{SkipAI: true}, nil)
	s.prompter = &fakePrompter{t: t, answers: manual(map[string][]any{})}

	if err := s.CreateCommit(context.Background()); err == nil {
		t.Fatal("expected commit error")
	}
	// Captures: 1 before staging, 2 after staging, 3 after the commit hook may have staged files.
	if repo.before.Fingerprint != "1" || repo.staged != "3" {
		t.Errorf("restored from capture %s to %s, want 3 to 1", repo.staged, repo.before.Fingerprint)
	}
}

func TestCreateCommit_EmptyConfirmation(t *testing.T) {
	t.Parallel()
	repo := &fakeRepo{empty: true}
	s := NewCommitService(repo, &model.CommitOptions{SkipAI: true}, &config.Config{})
	s.prompter = &fakePrompter{t: t, answers: manual(map[string][]any{"empty": {false, true}})}
	if err := s.CreateCommit(t.Context()); !errors.Is(err, utils.ErrNoChanges) || len(repo.commits) != 0 || repo.restored != 1 {
		t.Fatalf("declined empty commit: err=%v commits=%v restores=%d", err, repo.commits, repo.restored)
	}
	if err := s.CreateCommit(t.Context()); err != nil || !repo.allowEmpty || len(repo.commits) != 1 {
		t.Fatalf("confirmed empty commit: err=%v allowEmpty=%v commits=%v", err, repo.allowEmpty, repo.commits)
	}
	repo.empty = false
	s.prompter = &fakePrompter{t: t, answers: manual(map[string][]any{})}
	if err := s.CreateCommit(t.Context()); err != nil || repo.allowEmpty {
		t.Fatalf("ordinary commit: err=%v allowEmpty=%v", err, repo.allowEmpty)
	}
}

func TestCreateCommit_AcceptAIMessageForEmptyCommit(t *testing.T) {
	t.Parallel()
	repo := &fakeRepo{empty: true}
	s := NewCommitService(repo, &model.CommitOptions{}, aiServer(t, respondWithMessage))
	s.prompter = &fakePrompter{t: t, answers: map[string][]any{
		"empty": {true}, "use-ai": {true}, "accept": {ui.AcceptAndCommit},
	}}
	if err := s.CreateCommit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !repo.allowEmpty || len(repo.commits) != 1 || repo.commits[0] != "from ai" {
		t.Fatalf("allowEmpty=%v commits=%v", repo.allowEmpty, repo.commits)
	}
}
