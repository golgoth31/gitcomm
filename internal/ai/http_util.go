package ai

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	defaultAITimeout     = 30 * time.Second
	maxAIResponseBytes   = 1 << 20 // 1 MiB
	maxAIErrorBodyBytes  = 512
	defaultCommitTimeout = 30 * time.Second
)

func providerTimeout(timeout time.Duration) time.Duration {
	if timeout <= 0 {
		return defaultAITimeout
	}
	return timeout
}

func newAIHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: providerTimeout(timeout),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("stopped after 3 redirects")
			}
			if len(via) > 0 && req.URL.Host != via[0].URL.Host {
				return fmt.Errorf("refusing redirect to different host %s", req.URL.Host)
			}
			return nil
		},
	}
}

func readLimitedBody(r io.Reader, limit int64) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, limit))
}

func truncateForError(body []byte) string {
	if len(body) <= maxAIErrorBodyBytes {
		return string(body)
	}
	return string(body[:maxAIErrorBodyBytes]) + "…"
}
