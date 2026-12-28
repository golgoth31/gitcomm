package ai

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/golgoth31/gitcomm/internal/model"
	"github.com/golgoth31/gitcomm/internal/utils"
	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
)

const (
	defaultAITimeout    = 30 * time.Second
	maxAIResponseBytes  = 1 << 20 // 1 MiB
	maxAIErrorBodyBytes = 512
)

var (
	errResponseTruncated = fmt.Errorf("%w: response truncated (increase max_tokens)", utils.ErrAIProviderUnavailable)
	errResponseEmpty     = fmt.Errorf("%w: empty response from API", utils.ErrAIProviderUnavailable)
)

func providerTimeout(timeout time.Duration) time.Duration {
	if timeout <= 0 {
		return defaultAITimeout
	}
	return timeout
}

// newAIHTTPClient returns the client every provider must use. It caps response
// bodies and never re-sends a request to another host or over a downgraded scheme.
func newAIHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   providerTimeout(timeout),
		Transport: limitedTransport{},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("stopped after 3 redirects")
			}
			if len(via) > 0 && (req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme) {
				return fmt.Errorf("refusing redirect to %s://%s", req.URL.Scheme, req.URL.Host)
			}
			return nil
		},
	}
}

type limitedTransport struct{}

func (limitedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return limitResponse(http.DefaultTransport.RoundTrip(req))
}

// newOpenAIClient returns an OpenAI SDK client for config, which may leave the endpoint empty.
func newOpenAIClient(config *model.AIProviderConfig, defaultURL string) openai.Client {
	baseURL := endpointOrDefault(config.Endpoint, defaultURL)
	timeout := providerTimeout(config.Timeout)
	opts := []option.RequestOption{
		option.WithAPIKey(config.APIKey),
		option.WithBaseURL(baseURL),
		option.WithHTTPClient(newAIHTTPClient(timeout)),
		option.WithRequestTimeout(timeout),
		option.WithMiddleware(limitOpenAIResponse),
	}
	if endpointUsesLoopbackHTTP(baseURL) {
		opts = append(opts, option.WithUnsafeAllowHTTP())
	}
	return openai.NewClient(opts...)
}

// limitOpenAIResponse applies the cap as SDK middleware: the OpenAI SDK replaces the
// client's transport for loopback HTTP endpoints.
func limitOpenAIResponse(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
	return limitResponse(next(req))
}

func limitResponse(resp *http.Response, err error) (*http.Response, error) {
	if err != nil {
		return resp, err
	}
	// Fails, rather than ending early, once the limit is exceeded
	resp.Body = http.MaxBytesReader(nil, resp.Body, maxAIResponseBytes)
	return resp, nil
}

func truncateForError(body []byte) string {
	if len(body) <= maxAIErrorBodyBytes {
		return string(body)
	}
	return string(body[:maxAIErrorBodyBytes]) + "…"
}
