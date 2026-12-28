package ai

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/golgoth31/gitcomm/internal/utils"
)

// validateProviderEndpoint ensures custom AI endpoints use HTTPS, except loopback HTTP.
func validateProviderEndpoint(endpoint string) error {
	if strings.TrimSpace(endpoint) == "" {
		return fmt.Errorf("%w: endpoint is empty", utils.ErrAIProviderUnavailable)
	}

	parsed, err := url.Parse(endpoint)
	if err != nil {
		return fmt.Errorf("%w: invalid endpoint: %v", utils.ErrAIProviderUnavailable, err)
	}
	if parsed.Scheme == "" || parsed.Hostname() == "" {
		return fmt.Errorf("%w: endpoint must include scheme and host", utils.ErrAIProviderUnavailable)
	}

	switch strings.ToLower(parsed.Scheme) {
	case "https":
		return nil
	case "http":
		if isLoopbackHost(parsed.Hostname()) {
			return nil
		}
		return fmt.Errorf("%w: HTTP endpoints are allowed only for localhost", utils.ErrAIProviderUnavailable)
	default:
		return fmt.Errorf("%w: endpoint scheme must be https or http", utils.ErrAIProviderUnavailable)
	}
}

// endpointOrDefault returns the configured endpoint. Providers always pass the result to
// their SDK, because an SDK without a base URL reads one from the environment.
func endpointOrDefault(endpoint, defaultURL string) string {
	if endpoint == "" {
		return defaultURL
	}
	return endpoint
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func endpointUsesLoopbackHTTP(endpoint string) bool {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	return strings.EqualFold(parsed.Scheme, "http") && isLoopbackHost(parsed.Hostname())
}
