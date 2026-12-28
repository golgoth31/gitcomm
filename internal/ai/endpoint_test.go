package ai

import "testing"

func TestValidateProviderEndpoint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		endpoint string
		wantErr  bool
	}{
		{name: "https", endpoint: "https://api.openai.com/v1", wantErr: false},
		{name: "loopback http", endpoint: "http://127.0.0.1:8080/v1", wantErr: false},
		{name: "localhost http", endpoint: "http://localhost:11434/v1", wantErr: false},
		{name: "remote http", endpoint: "http://example.com/v1", wantErr: true},
		{name: "missing host", endpoint: "https://", wantErr: true},
		{name: "missing hostname", endpoint: "https://:443", wantErr: true},
		{name: "empty", endpoint: " ", wantErr: true},
		{name: "ipv6 loopback http", endpoint: "http://[::1]:8080", wantErr: false},
		{name: "loopback prefix", endpoint: "http://127.0.0.1.evil.example", wantErr: true},
		{name: "loopback userinfo", endpoint: "http://localhost@evil.example", wantErr: true},
		{name: "unspecified address", endpoint: "http://0.0.0.0:1", wantErr: true},
		{name: "file scheme", endpoint: "file:///tmp/api", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateProviderEndpoint(tt.endpoint)
			if tt.wantErr && err == nil {
				t.Fatalf("validateProviderEndpoint(%q) error = nil, want error", tt.endpoint)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("validateProviderEndpoint(%q) error = %v, want nil", tt.endpoint, err)
			}
		})
	}
}
