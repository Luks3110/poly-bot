// Package execution provides RPC client pooling and management for the arbitrage engine.
package execution

import (
	"errors"
	"strings"
	"testing"
)

func TestParseRPCEndpoints(t *testing.T) {
	tests := []struct {
		name          string
		rpcURL        string
		expectedCount int
		expectError   bool
		errorContains string
	}{
		{
			name:          "valid 3 endpoints",
			rpcURL:        "https://rpc1.com,https://rpc2.com,https://rpc3.com",
			expectedCount: 3,
			expectError:   false,
		},
		{
			name:          "valid 3 endpoints with whitespace",
			rpcURL:        "https://rpc1.com, https://rpc2.com , https://rpc3.com",
			expectedCount: 3,
			expectError:   false,
		},
		{
			name:          "valid 5 endpoints",
			rpcURL:        "https://rpc1.com,https://rpc2.com,https://rpc3.com,https://rpc4.com,https://rpc5.com",
			expectedCount: 5,
			expectError:   false,
		},
		{
			name:          "valid 4 endpoints with http",
			rpcURL:        "http://rpc1.com,http://rpc2.com,http://rpc3.com,http://rpc4.com",
			expectedCount: 4,
			expectError:   false,
		},
		{
			name:          "valid 3 endpoints with ports",
			rpcURL:        "https://rpc1.com:443,https://rpc2.com:443,https://rpc3.com:443",
			expectedCount: 3,
			expectError:   false,
		},
		{
			name:          "error: only 2 endpoints",
			rpcURL:        "https://rpc1.com,https://rpc2.com",
			expectedCount: 0,
			expectError:   true,
			errorContains: "must contain 3-5 comma-separated endpoints, got 2",
		},
		{
			name:          "error: 6 endpoints",
			rpcURL:        "https://rpc1.com,https://rpc2.com,https://rpc3.com,https://rpc4.com,https://rpc5.com,https://rpc6.com",
			expectedCount: 0,
			expectError:   true,
			errorContains: "must contain 3-5 comma-separated endpoints, got 6",
		},
		{
			name:          "error: empty string",
			rpcURL:        "",
			expectedCount: 0,
			expectError:   true,
			errorContains: "must contain 3-5 comma-separated endpoints, got 0",
		},
		{
			name:          "error: invalid URL format",
			rpcURL:        "not-a-url,https://rpc2.com,https://rpc3.com",
			expectedCount: 0,
			expectError:   true,
			errorContains: "invalid RPC endpoint format",
		},
		{
			name:          "error: invalid scheme",
			rpcURL:        "ftp://rpc1.com,https://rpc2.com,https://rpc3.com",
			expectedCount: 0,
			expectError:   true,
			errorContains: "must use http:// or https:// scheme",
		},
		{
			name:          "error: missing scheme",
			rpcURL:        "rpc1.com,https://rpc2.com,https://rpc3.com",
			expectedCount: 0,
			expectError:   true,
			errorContains: "must use http:// or https:// scheme",
		},
		{
			name:          "error: missing host",
			rpcURL:        "https://,https://rpc2.com,https://rpc3.com",
			expectedCount: 0,
			expectError:   true,
			errorContains: "missing host",
		},
		{
			name:          "error: only whitespace",
			rpcURL:        "  ,  ,  ",
			expectedCount: 0,
			expectError:   true,
			errorContains: "must contain 3-5 comma-separated endpoints, got 0",
		},
		{
			name:          "valid: mix of whitespace",
			rpcURL:        "  https://rpc1.com  ,  https://rpc2.com  ,  https://rpc3.com  ",
			expectedCount: 3,
			expectError:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ParseRPCEndpoints(tt.rpcURL)

			if tt.expectError {
				if err == nil {
					t.Errorf("ParseRPCEndpoints() expected error but got nil")
					return
				}
				if tt.errorContains != "" && !strings.Contains(err.Error(), tt.errorContains) {
					t.Errorf("ParseRPCEndpoints() error = %v, want error containing %q", err, tt.errorContains)
				}
				return
			}

			if err != nil {
				t.Errorf("ParseRPCEndpoints() unexpected error: %v", err)
				return
			}

			if len(result) != tt.expectedCount {
				t.Errorf("ParseRPCEndpoints() got %d endpoints, want %d", len(result), tt.expectedCount)
			}

			// Verify all endpoints are trimmed and valid
			for _, endpoint := range result {
				if strings.TrimSpace(endpoint) != endpoint {
					t.Errorf("ParseRPCEndpoints() endpoint %q has untrimmed whitespace", endpoint)
				}
			}
		})
	}
}

func TestParseRPCEndpoints_Errors(t *testing.T) {
	t.Run("ErrInsufficientRPCEndpoints", func(t *testing.T) {
		_, err := ParseRPCEndpoints("https://rpc1.com,https://rpc2.com")
		if !errors.Is(err, ErrInsufficientRPCEndpoints) {
			t.Errorf("ParseRPCEndpoints() error = %v, want ErrInsufficientRPCEndpoints", err)
		}
	})

	t.Run("ErrTooManyRPCEndpoints", func(t *testing.T) {
		_, err := ParseRPCEndpoints("https://rpc1.com,https://rpc2.com,https://rpc3.com,https://rpc4.com,https://rpc5.com,https://rpc6.com")
		if !errors.Is(err, ErrTooManyRPCEndpoints) {
			t.Errorf("ParseRPCEndpoints() error = %v, want ErrTooManyRPCEndpoints", err)
		}
	})

	t.Run("ErrInvalidRPCEndpointFormat", func(t *testing.T) {
		_, err := ParseRPCEndpoints("not-a-url,https://rpc2.com,https://rpc3.com")
		if !errors.Is(err, ErrInvalidRPCEndpointFormat) {
			t.Errorf("ParseRPCEndpoints() error = %v, want ErrInvalidRPCEndpointFormat", err)
		}
	})
}
