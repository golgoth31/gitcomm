package ai

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/utils"
)

type providerCase struct {
	name string
	new  func(*model.AIProviderConfig) AIProvider
	// body returns a successful API response with the given text and stop reason
	body func(text string, truncated bool) string
}

func chatBody(text string, truncated bool) string {
	reason := "stop"
	if truncated {
		reason = "length"
	}
	return fmt.Sprintf(`{"choices":[{"index":0,"finish_reason":%q,"message":{"role":"assistant","content":%q}}]}`, reason, text)
}

func providerCases() []providerCase {
	return []providerCase{
		{"openai", NewOpenAIProvider, func(text string, truncated bool) string {
			status := "completed"
			if truncated {
				status = "incomplete"
			}
			return fmt.Sprintf(`{"id":"r","object":"response","status":%q,"output":[{"type":"message","id":"m","role":"assistant","status":%q,"content":[{"type":"output_text","text":%q,"annotations":[]}]}]}`, status, status, text)
		}},
		{"anthropic", NewAnthropicProvider, func(text string, truncated bool) string {
			reason := "end_turn"
			if truncated {
				reason = "max_tokens"
			}
			return fmt.Sprintf(`{"id":"m","type":"message","role":"assistant","model":"m","stop_reason":%q,"content":[{"type":"text","text":%q}],"usage":{"input_tokens":1,"output_tokens":1}}`, reason, text)
		}},
		{"openrouter", NewOpenRouterProvider, chatBody},
		{"mistral", NewMistralProvider, chatBody},
		{"local", NewLocalProvider, chatBody},
	}
}

func testState() *model.RepositoryState {
	return &model.RepositoryState{StagedFiles: []model.FileChange{{Path: "a.go", Status: "modified", Diff: "+x"}}}
}

func testProviderConfig(endpoint string) *model.AIProviderConfig {
	return &model.AIProviderConfig{APIKey: "test-key", Model: "m", Endpoint: endpoint, Timeout: 5 * time.Second}
}

func serveBody(t *testing.T, body string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestProviders_ReturnCompleteResponse(t *testing.T) {
	t.Parallel()
	for _, tc := range providerCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			endpoint := serveBody(t, tc.body("feat: add x", false))
			got, err := tc.new(testProviderConfig(endpoint)).GenerateCommitMessage(context.Background(), testState())
			if err != nil || got != "feat: add x" {
				t.Fatalf("GenerateCommitMessage() = %q, %v", got, err)
			}
		})
	}
}

func TestProviders_RejectUnusableResponse(t *testing.T) {
	t.Parallel()
	for _, tc := range providerCases() {
		tests := []struct {
			name    string
			body    string
			wantErr string
		}{
			{"truncated", tc.body("feat: add x\n\nThis is cut", true), "truncated"},
			{"oversized", tc.body(strings.Repeat("x", maxAIResponseBytes+1), false), "too large"},
			{"empty", tc.body("", false), "empty response"},
			{"no content", `{}`, ""},
		}
		for _, tt := range tests {
			t.Run(tc.name+"/"+tt.name, func(t *testing.T) {
				t.Parallel()
				endpoint := serveBody(t, tt.body)
				got, err := tc.new(testProviderConfig(endpoint)).GenerateCommitMessage(context.Background(), testState())
				if !errors.Is(err, utils.ErrAIProviderUnavailable) || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("GenerateCommitMessage() = %.40q, %v; want %q error", got, err, tt.wantErr)
				}
			})
		}
	}
}

func TestProviders_PreserveCancellation(t *testing.T) {
	t.Parallel()
	for _, tc := range providerCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			started := make(chan struct{}, 10)
			server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				started <- struct{}{}
				<-r.Context().Done()
			}))
			defer server.Close()

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go func() { <-started; cancel() }()
			_, err := tc.new(testProviderConfig(server.URL)).GenerateCommitMessage(ctx, testState())
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %v, want context.Canceled", err)
			}
		})
	}
}

func TestProviders_RejectRemoteHTTPEndpoint(t *testing.T) {
	t.Parallel()
	for _, tc := range providerCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := tc.new(testProviderConfig("http://192.0.2.1/v1")).GenerateCommitMessage(context.Background(), testState())
			if err == nil || !strings.Contains(err.Error(), "only for localhost") {
				t.Fatalf("error = %v, want HTTPS-only error", err)
			}
		})
	}
}

func TestProviders_IgnoreBaseURLFromEnvironment(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	t.Setenv("ANTHROPIC_BASE_URL", server.URL)
	t.Setenv("OPENAI_BASE_URL", server.URL)

	for _, tc := range providerCases() {
		if tc.name == "local" {
			continue // has no default endpoint
		}
		t.Run(tc.name, func(t *testing.T) {
			hits.Store(0)
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			cfg := testProviderConfig("")
			cfg.APIKey = "invalid"
			provider := tc.new(cfg)
			blockNetwork(t)
			_, _ = provider.GenerateCommitMessage(ctx, testState())
			if n := hits.Load(); n != 0 {
				t.Fatalf("request sent to endpoint from environment (%d hits)", n)
			}
		})
	}
}

// blockNetwork makes every non-loopback dial of the default transport fail.
func blockNetwork(t *testing.T) {
	t.Helper()
	original := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if !isLoopbackHost(r.URL.Hostname()) {
			return nil, errors.New("network blocked in tests")
		}
		return original.RoundTrip(r)
	})
	t.Cleanup(func() { http.DefaultTransport = original })
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNewAIHTTPClient_RedirectPolicy(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		from    string
		to      string
		hops    int
		wantErr bool
	}{
		{"same host", "https://h.example/a", "https://h.example/b", 1, false},
		{"loopback http", "http://127.0.0.1:1/a", "http://127.0.0.1:1/b", 1, false},
		{"different host", "https://h.example/a", "https://evil.example/a", 1, true},
		{"https to http", "https://h.example/a", "http://h.example/a", 1, true},
		{"too many", "https://h.example/a", "https://h.example/b", 3, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			from, _ := url.Parse(tt.from)
			to, _ := url.Parse(tt.to)
			via := make([]*http.Request, tt.hops)
			for i := range via {
				via[i] = &http.Request{URL: from}
			}
			err := newAIHTTPClient(time.Second).CheckRedirect(&http.Request{URL: to}, via)
			if (err != nil) != tt.wantErr {
				t.Fatalf("CheckRedirect() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestProviders_RefuseCrossHostRedirect(t *testing.T) {
	t.Parallel()
	for _, tc := range providerCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var hits atomic.Int32
			target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
			defer target.Close()
			source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, target.URL+r.URL.Path, http.StatusTemporaryRedirect)
			}))
			defer source.Close()

			if _, err := tc.new(testProviderConfig(source.URL)).GenerateCommitMessage(context.Background(), testState()); err == nil {
				t.Error("expected redirect error")
			}
			if hits.Load() != 0 {
				t.Error("diff was re-sent to a different host")
			}
		})
	}
}
