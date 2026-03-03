// Package execution provides RPC client pooling and management for the arbitrage engine.
// This package handles connecting to multiple Polygon RPC endpoints with automatic
// rotation, rate limiting, health checking, and circuit breaker-based error handling.
package execution

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	// These will be used in subsequent tasks
	// "github.com/ethereum/go-ethereum"
	// "github.com/ethereum/go-ethereum/ethclient"
	// "github.com/sony/gobreaker"
)

// RPCErrorType represents different categories of RPC errors for classification.
type RPCErrorType string

const (
	// ErrorTypeTimeout indicates a request timeout or deadline exceeded.
	ErrorTypeTimeout RPCErrorType = "timeout"
	// ErrorTypeRateLimit indicates a rate limit was exceeded (HTTP 429).
	ErrorTypeRateLimit RPCErrorType = "rate_limit"
	// ErrorTypeInvalidNonce indicates a transaction nonce issue (too low or too high).
	ErrorTypeInvalidNonce RPCErrorType = "invalid_nonce"
	// ErrorTypeInsufficientFunds indicates the account lacks funds for the transaction.
	ErrorTypeInsufficientFunds RPCErrorType = "insufficient_funds"
	// ErrorTypeNetwork indicates a network connectivity issue.
	ErrorTypeNetwork RPCErrorType = "network"
	// ErrorTypeUnknown indicates an error that could not be classified.
	ErrorTypeUnknown RPCErrorType = "unknown"
)

// ErrInsufficientRPCEndpoints is returned when too few endpoints are provided.
var ErrInsufficientRPCEndpoints = errors.New("insufficient RPC endpoints")

// ErrTooManyRPCEndpoints is returned when too many endpoints are provided.
var ErrTooManyRPCEndpoints = errors.New("too many RPC endpoints")

// ErrInvalidRPCEndpointFormat is returned when an endpoint has an invalid URL format.
var ErrInvalidRPCEndpointFormat = errors.New("invalid RPC endpoint format")

// RPCPoolConfig holds configuration for the RPC client pool.
type RPCPoolConfig struct {
	// MaxEndpoints is the maximum number of RPC endpoints to use (3-5).
	MaxEndpoints int
	// RateLimit is the maximum number of concurrent RPC calls per endpoint.
	RateLimit int
	// HealthCheckInterval is how often to check endpoint health.
	HealthCheckInterval time.Duration
	// MaxConsecutiveFailures is the number of failures before removing an endpoint.
	MaxConsecutiveFailures int
	// CircuitBreakerErrorThreshold is the error rate (0-1) to trip the circuit breaker.
	CircuitBreakerErrorThreshold float64
	// CircuitBreakerWindow is the time window for circuit breaker error rate calculation.
	CircuitBreakerWindow time.Duration
}

// DefaultRPCPoolConfig returns a configuration with sensible defaults.
func DefaultRPCPoolConfig() RPCPoolConfig {
	return RPCPoolConfig{
		MaxEndpoints:                  5,
		RateLimit:                     20,
		HealthCheckInterval:           30 * time.Second,
		MaxConsecutiveFailures:        3,
		CircuitBreakerErrorThreshold:  0.10, // 10%
		CircuitBreakerWindow:          60 * time.Second,
	}
}

// ParseRPCEndpoints parses and validates comma-separated RPC endpoint URLs.
// The input string should contain 3-5 comma-separated HTTP/HTTPS URLs.
// Whitespace around URLs is trimmed. Empty strings after trimming are filtered out.
//
// Parameters:
//   - rpcURL: Comma-separated list of RPC endpoint URLs (e.g., "https://rpc1.com,https://rpc2.com,https://rpc3.com")
//
// Returns:
//   - []string: Parsed and validated endpoint URLs
//   - error: ErrInsufficientRPCEndpoints if fewer than 3 endpoints provided
//   - error: ErrTooManyRPCEndpoints if more than 5 endpoints provided
//   - error: ErrInvalidRPCEndpointFormat if any endpoint is not a valid HTTP/HTTPS URL
func ParseRPCEndpoints(rpcURL string) ([]string, error) {
	// Split by comma
	parts := strings.Split(rpcURL, ",")

	// Trim whitespace and filter empty strings
	endpoints := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			endpoints = append(endpoints, trimmed)
		}
	}

	// Validate minimum endpoint count
	if len(endpoints) < 3 {
		return nil, fmt.Errorf("%w: POLY_RPC_URL must contain 3-5 comma-separated endpoints, got %d", ErrInsufficientRPCEndpoints, len(endpoints))
	}

	// Validate maximum endpoint count
	if len(endpoints) > 5 {
		return nil, fmt.Errorf("%w: POLY_RPC_URL must contain 3-5 comma-separated endpoints, got %d", ErrTooManyRPCEndpoints, len(endpoints))
	}

	// Validate each endpoint format
	for _, endpoint := range endpoints {
		// Parse URL to validate format
		parsed, err := url.Parse(endpoint)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %v", ErrInvalidRPCEndpointFormat, endpoint, err)
		}

		// Validate scheme is http or https
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return nil, fmt.Errorf("%w: %s must use http:// or https:// scheme", ErrInvalidRPCEndpointFormat, endpoint)
		}

		// Validate host is not empty
		if parsed.Host == "" {
			return nil, fmt.Errorf("%w: %s missing host", ErrInvalidRPCEndpointFormat, endpoint)
		}
	}

	return endpoints, nil
}
