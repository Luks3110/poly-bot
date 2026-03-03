// Package execution provides tests for the RPC client pool.
package execution

import (
	"errors"
	"strings"
	"testing"
	"time"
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

func TestIsRetryableError(t *testing.T) {
	tests := []struct {
		name     string
		errorType RPCErrorType
		expected bool
	}{
		{"timeout is retryable", ErrorTypeTimeout, true},
		{"network is retryable", ErrorTypeNetwork, true},
		{"rate limit is retryable", ErrorTypeRateLimit, true},
		{"unknown is not retryable", ErrorTypeUnknown, false},
		{"invalid nonce is not retryable", ErrorTypeInvalidNonce, false},
		{"insufficient funds is not retryable", ErrorTypeInsufficientFunds, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsRetryableError(tt.errorType)
			if result != tt.expected {
				t.Errorf("IsRetryableError(%v) = %v, want %v", tt.errorType, result, tt.expected)
			}
		})
	}
}

func TestDefaultRPCPoolConfig(t *testing.T) {
	config := DefaultRPCPoolConfig()

	if config.MaxEndpoints != 5 {
		t.Errorf("MaxEndpoints = %d, want 5", config.MaxEndpoints)
	}
	if config.RateLimit != 20 {
		t.Errorf("RateLimit = %d, want 20", config.RateLimit)
	}
	if config.HealthCheckInterval != 30*time.Second {
		t.Errorf("HealthCheckInterval = %v, want 30s", config.HealthCheckInterval)
	}
	if config.MaxConsecutiveFailures != 3 {
		t.Errorf("MaxConsecutiveFailures = %d, want 3", config.MaxConsecutiveFailures)
	}
	if config.CircuitBreakerErrorThreshold != 0.10 {
		t.Errorf("CircuitBreakerErrorThreshold = %v, want 0.10", config.CircuitBreakerErrorThreshold)
	}
	if config.CircuitBreakerWindow != 60*time.Second {
		t.Errorf("CircuitBreakerWindow = %v, want 60s", config.CircuitBreakerWindow)
	}
	if config.RPCTimeout != 10*time.Second {
		t.Errorf("RPCTimeout = %v, want 10s", config.RPCTimeout)
	}
	if config.MaxRetries != 3 {
		t.Errorf("MaxRetries = %d, want 3", config.MaxRetries)
	}
}

func TestRPCError(t *testing.T) {
	originalErr := errors.New("network timeout")
	rpcErr := &RPCError{
		Type:      ErrorTypeTimeout,
		RawError:  originalErr,
		Retries:   2,
		Timestamp: time.Now(),
	}

	errStr := rpcErr.Error()
	if !strings.Contains(errStr, "timeout") {
		t.Errorf("Error string missing 'timeout': %s", errStr)
	}
	if !strings.Contains(errStr, "network timeout") {
		t.Errorf("Error string missing 'network timeout': %s", errStr)
	}
	if !strings.Contains(errStr, "retries: 2") {
		t.Errorf("Error string missing 'retries: 2': %s", errStr)
	}

	// Test Unwrap
	unwrapped := rpcErr.Unwrap()
	if unwrapped != originalErr {
		t.Errorf("Unwrap() = %v, want %v", unwrapped, originalErr)
	}
}

func TestClassifyRPCError(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		errorType RPCErrorType
	}{
		{"timeout error", errors.New("context deadline exceeded"), ErrorTypeTimeout},
		{"timeout error 2", errors.New("request timeout"), ErrorTypeTimeout},
		{"deadline exceeded", errors.New("deadline exceeded"), ErrorTypeTimeout},
		{"rate limit error", errors.New("rate limit exceeded"), ErrorTypeRateLimit},
		{"429 error", errors.New("HTTP 429"), ErrorTypeRateLimit},
		{"too many requests", errors.New("too many requests"), ErrorTypeRateLimit},
		{"invalid nonce low", errors.New("nonce too low"), ErrorTypeInvalidNonce},
		{"invalid nonce high", errors.New("nonce too high"), ErrorTypeInvalidNonce},
		{"invalid nonce", errors.New("invalid nonce"), ErrorTypeInvalidNonce},
		{"insufficient funds", errors.New("insufficient funds"), ErrorTypeInsufficientFunds},
		{"exceeds balance", errors.New("exceeds balance"), ErrorTypeInsufficientFunds},
		{"not enough funds", errors.New("not enough funds"), ErrorTypeInsufficientFunds},
		{"network error", errors.New("network error"), ErrorTypeNetwork},
		{"connection refused", errors.New("connection refused"), ErrorTypeNetwork},
		{"connection reset", errors.New("connection reset"), ErrorTypeNetwork},
		{"eof", errors.New("unexpected EOF"), ErrorTypeNetwork},
		{"unknown error", errors.New("some unknown error"), ErrorTypeUnknown},
		{"nil error", nil, ErrorTypeUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errorType := ClassifyRPCError(tt.err)
			if errorType != tt.errorType {
				t.Errorf("ClassifyRPCError(%v) = %v, want %v", tt.err, errorType, tt.errorType)
			}
		})
	}
}

// TestNewRPCPool tests pool creation - skipped because it requires actual RPC endpoints
func TestNewRPCPool(t *testing.T) {
	// This would require real or mocked RPC endpoints
	// For now, just test the configuration parsing logic
	t.Skip("Skipping - requires mock RPC endpoints for full testing")
}

// TestCircuitBreakerIntegration tests that the circuit breaker is properly initialized
func TestCircuitBreakerIntegration(t *testing.T) {
	t.Skip("Skipping - requires mock RPC endpoints for full testing")
}

// TestHealthStatus tests health status reporting
func TestHealthStatus(t *testing.T) {
	t.Skip("Skipping - requires mock RPC endpoints for full testing")
}

// TestCircuitBreakerState tests circuit breaker state retrieval
func TestCircuitBreakerState(t *testing.T) {
	t.Skip("Skipping - requires mock RPC endpoints for full testing")
}

// Benchmark ClassifyRPCError
func BenchmarkClassifyRPCError(b *testing.B) {
	testErr := errors.New("network connection timeout")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ClassifyRPCError(testErr)
	}
}

// Benchmark IsRetryableError
func BenchmarkIsRetryableError(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		IsRetryableError(ErrorTypeTimeout)
	}
}

// Benchmark ParseRPCEndpoints
func BenchmarkParseRPCEndpoints(b *testing.B) {
	rpcURL := "https://rpc1.com,https://rpc2.com,https://rpc3.com,https://rpc4.com,https://rpc5.com"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ParseRPCEndpoints(rpcURL)
	}
}
