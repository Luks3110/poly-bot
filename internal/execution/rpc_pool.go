// Package execution provides RPC client pooling and management for the arbitrage engine.
// This package handles connecting to multiple Polygon RPC endpoints with automatic
// rotation, rate limiting, health checking, and circuit breaker-based error handling.
package execution

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/frn-lucas/poly-bot/internal/audit"
	"github.com/sony/gobreaker"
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

// RPCError represents a classified RPC error with retry information
type RPCError struct {
	Type      RPCErrorType
	RawError  error
	Retries   int
	Timestamp time.Time
}

// Error implements the error interface
func (e *RPCError) Error() string {
	return fmt.Sprintf("%s: %v (retries: %d)", e.Type, e.RawError, e.Retries)
}

// Unwrap returns the underlying error
func (e *RPCError) Unwrap() error {
	return e.RawError
}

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
	// RPCTimeout is the timeout for individual RPC calls.
	RPCTimeout time.Duration
	// MaxRetries is the maximum number of retries per request.
	MaxRetries int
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
		RPCTimeout:                    10 * time.Second,
		MaxRetries:                    3,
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

// IsRetryableError returns whether an error type is retryable
func IsRetryableError(errorType RPCErrorType) bool {
	switch errorType {
	case ErrorTypeTimeout, ErrorTypeNetwork, ErrorTypeRateLimit:
		return true
	case ErrorTypeInvalidNonce, ErrorTypeInsufficientFunds, ErrorTypeUnknown:
		return false
	default:
		return false
	}
}

// RPCClient wraps an ethclient with health tracking
type RPCClient struct {
	url                 string
	client              *ethclient.Client
	mu                  sync.RWMutex
	healthy             bool
	lastCheck           time.Time
	consecutiveFailures int
}

// RPCPool manages a pool of RPC clients with round-robin selection and circuit breaking
type RPCPool struct {
	clients              []*RPCClient
	currentIndex         int
	mu                   sync.RWMutex
	config               RPCPoolConfig
	circuitBreaker       *gobreaker.CircuitBreaker
	sem                  chan struct{} // Semaphore for rate limiting
	errorRates           map[string]int // Track per-endpoint errors
	errorRatesMu         sync.RWMutex
	ctx                  context.Context
	cancel               context.CancelFunc
	wg                   sync.WaitGroup
	auditLogger          *audit.Logger
}

// NewRPCPool creates a new RPC client pool
func NewRPCPool(config RPCPoolConfig, rawRPCURL string, auditLogger *audit.Logger) (*RPCPool, error) {
	if config.RateLimit == 0 {
		config = DefaultRPCPoolConfig()
	}

	// Parse and validate endpoints
	endpoints, err := ParseRPCEndpoints(rawRPCURL)
	if err != nil {
		return nil, err
	}

	// Create circuit breaker with configurable error rate threshold
	cbSettings := gobreaker.Settings{
		Name: "rpc-pool",
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			if counts.Requests == 0 {
				return false
			}
			// Trip if consecutive failures > 2 OR error rate > threshold
			return counts.ConsecutiveFailures > 2 ||
				(float64(counts.TotalFailures)/float64(counts.Requests)) > config.CircuitBreakerErrorThreshold
		},
		Timeout: config.CircuitBreakerWindow,
		OnStateChange: func(name string, from, to gobreaker.State) {
			if auditLogger != nil {
				stateStr := "unknown"
				switch to {
				case gobreaker.StateClosed:
					stateStr = "closed"
				case gobreaker.StateOpen:
					stateStr = "open"
				case gobreaker.StateHalfOpen:
					stateStr = "half-open"
				}
				event := audit.NewCircuitBreakEvent(
					fmt.Sprintf("state change: %v -> %v", from, to),
					"rpc_pool",
					stateStr,
				)
				auditLogger.LogCircuitBreak(event)
			}
		},
	}

	circuitBreaker := gobreaker.NewCircuitBreaker(cbSettings)

	ctx, cancel := context.WithCancel(context.Background())

	pool := &RPCPool{
		currentIndex:   0,
		config:         config,
		circuitBreaker: circuitBreaker,
		sem:            make(chan struct{}, config.RateLimit),
		errorRates:     make(map[string]int),
		ctx:            ctx,
		cancel:         cancel,
		auditLogger:    auditLogger,
	}

	// Initialize clients for each endpoint
	for _, endpoint := range endpoints {
		client, err := ethclient.Dial(endpoint)
		if err != nil {
			cancel()
			return nil, fmt.Errorf("failed to dial RPC endpoint %s: %w", endpoint, err)
		}

		rpcClient := &RPCClient{
			url:       endpoint,
			client:    client,
			healthy:   true,
			lastCheck: time.Now(),
		}

		pool.clients = append(pool.clients, rpcClient)
	}

	// Start health check goroutine
	pool.wg.Add(1)
	go pool.healthCheckLoop()

	return pool, nil
}

// Call executes an RPC method with automatic retries and endpoint rotation
func (p *RPCPool) Call(ctx context.Context, method string, args ...interface{}) (interface{}, error) {
	// Check circuit breaker state
	result, err := p.circuitBreaker.Execute(func() (interface{}, error) {
		return p.callWithRetry(ctx, method, args...)
	})

	if err != nil {
		// Check if error is from circuit breaker
		if p.circuitBreaker.State() == gobreaker.StateOpen {
			return nil, &RPCError{
				Type:      ErrorTypeNetwork,
				RawError:  fmt.Errorf("circuit breaker is open, rejecting requests"),
				Retries:   p.config.MaxRetries,
				Timestamp: time.Now(),
			}
		}
		return nil, err
	}

	return result, nil
}

// callWithRetry implements the retry logic with endpoint rotation
func (p *RPCPool) callWithRetry(ctx context.Context, method string, args ...interface{}) (interface{}, error) {
	var lastErr error
	backoff := 100 * time.Millisecond

	for attempt := 0; attempt <= p.config.MaxRetries; attempt++ {
		// Acquire rate limit semaphore
		select {
		case p.sem <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}

		// Ensure semaphore is released
		defer func() { <-p.sem }()

		// Get next healthy client
		client, idx := p.getNextClient()
		if client == nil {
			return nil, fmt.Errorf("no healthy RPC clients available")
		}

		// Execute RPC call with timeout
		callCtx, cancel := context.WithTimeout(ctx, p.config.RPCTimeout)
		result, err := p.executeRPC(callCtx, client, method, args...)
		cancel()

		if err == nil {
			// Success - record success and return
			client.mu.Lock()
			client.consecutiveFailures = 0
			client.healthy = true
			client.mu.Unlock()

			p.recordSuccess(p.clients[idx].url)
			p.logRPCCall(method, true, "", nil)
			return result, nil
		}

		// Classify error
		errType := ClassifyRPCError(err)
		rpcErr := &RPCError{
			Type:      errType,
			RawError:  err,
			Retries:   attempt,
			Timestamp: time.Now(),
		}

		// Update failure counters
		client.mu.Lock()
		client.consecutiveFailures++
		if client.consecutiveFailures >= p.config.MaxConsecutiveFailures {
			client.healthy = false
			p.logHealth(p.clients[idx].url, false, "consecutive failures exceeded threshold")
		}
		client.mu.Unlock()

		p.recordFailure(p.clients[idx].url)

		// Check if error is retryable
		if !IsRetryableError(errType) {
			p.logRPCCall(method, false, errType, err)
			return nil, rpcErr
		}

		// Log retry with exponential backoff
		if attempt < p.config.MaxRetries {
			p.logRetry(method, attempt+1, errType, backoff)

			// Wait with exponential backoff
			select {
			case <-time.After(backoff):
				// Continue to next attempt
			case <-ctx.Done():
				return nil, ctx.Err()
			}

			// Exponential backoff: 100ms, 400ms, 1.6s
			backoff = backoff * 4
		}

		// Store error for retry case
		lastErr = rpcErr
	}

	// All retries exhausted
	errorType := ClassifyRPCError(lastErr)
	p.logRPCCall(method, false, errorType, lastErr)
	return nil, &RPCError{
		Type:      errorType,
		RawError:  fmt.Errorf("max retries (%d) exceeded: %w", p.config.MaxRetries, lastErr),
		Retries:   p.config.MaxRetries,
		Timestamp: time.Now(),
	}
}

// executeRPC executes an RPC call on a specific client
func (p *RPCPool) executeRPC(ctx context.Context, client *RPCClient, method string, args ...interface{}) (interface{}, error) {
	client.mu.RLock()
	ethClient := client.client
	client.mu.RUnlock()

	switch method {
	case "eth_blockNumber":
		return ethClient.BlockNumber(ctx)

	case "eth_getBalance":
		if len(args) < 2 {
			return nil, fmt.Errorf("eth_getBalance requires account address and block number")
		}
		account, ok := args[0].(string)
		if !ok {
			return nil, fmt.Errorf("eth_getBalance account must be string")
		}
		blockNum, ok := args[1].(int64)
		if !ok {
			return nil, fmt.Errorf("eth_getBalance block number must be int64")
		}
		return ethClient.BalanceAt(ctx, common.HexToAddress(account), big.NewInt(blockNum))

	case "eth_getTransactionCount":
		if len(args) < 2 {
			return nil, fmt.Errorf("eth_getTransactionCount requires account address and block number")
		}
		account, ok := args[0].(string)
		if !ok {
			return nil, fmt.Errorf("eth_getTransactionCount account must be string")
		}
		blockNum, ok := args[1].(int64)
		if !ok {
			return nil, fmt.Errorf("eth_getTransactionCount block number must be int64")
		}
		return ethClient.NonceAt(ctx, common.HexToAddress(account), big.NewInt(blockNum))

	default:
		return nil, fmt.Errorf("unsupported RPC method: %s", method)
	}
}

// getNextClient returns the next healthy client using round-robin
func (p *RPCPool) getNextClient() (*RPCClient, int) {
	p.mu.Lock()
	defer p.mu.Unlock()

	for i := 0; i < len(p.clients); i++ {
		idx := (p.currentIndex + i) % len(p.clients)
		client := p.clients[idx]

		client.mu.RLock()
		healthy := client.healthy
		client.mu.RUnlock()

		if healthy {
			p.currentIndex = (idx + 1) % len(p.clients)
			return client, idx
		}
	}

	return nil, -1
}

// recordSuccess records a successful call
func (p *RPCPool) recordSuccess(endpoint string) {
	p.errorRatesMu.Lock()
	defer p.errorRatesMu.Unlock()

	p.errorRates[endpoint] = 0 // Reset error count on success
}

// recordFailure records a failed call
func (p *RPCPool) recordFailure(endpoint string) {
	p.errorRatesMu.Lock()
	defer p.errorRatesMu.Unlock()

	p.errorRates[endpoint]++
}

// healthCheckLoop runs periodic health checks on all clients
func (p *RPCPool) healthCheckLoop() {
	defer p.wg.Done()

	ticker := time.NewTicker(p.config.HealthCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-p.ctx.Done():
			return
		case <-ticker.C:
			p.checkAllClients()
		}
	}
}

// checkAllClients performs health checks on all clients
func (p *RPCPool) checkAllClients() {
	for _, client := range p.clients {
		ctx, cancel := context.WithTimeout(p.ctx, 5*time.Second)

		client.mu.Lock()
		// Check if client is still unhealthy
		if !client.healthy {
			// Try to recover unhealthy client
			blockNum, err := client.client.BlockNumber(ctx)
			if err == nil && blockNum > 0 {
				client.healthy = true
				client.consecutiveFailures = 0
			}
		} else {
			// Verify healthy client
			blockNum, err := client.client.BlockNumber(ctx)
			if err != nil || blockNum == 0 {
				client.consecutiveFailures++
				if client.consecutiveFailures >= p.config.MaxConsecutiveFailures {
					client.healthy = false
				}
			} else {
				client.consecutiveFailures = 0
			}
		}
		client.lastCheck = time.Now()
		client.mu.Unlock()

		cancel()
	}
}

// Close shuts down the RPC pool and closes all client connections
func (p *RPCPool) Close() {
	p.cancel()
	p.wg.Wait()

	for _, client := range p.clients {
		client.client.Close()
	}
}

// GetClient returns an ethclient for direct use (bypasses pool)
// Use sparingly - prefer Call() method for proper circuit breaking
func (p *RPCPool) GetClient(idx int) (*ethclient.Client, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	if idx < 0 || idx >= len(p.clients) {
		return nil, fmt.Errorf("client index out of range: %d", idx)
	}

	return p.clients[idx].client, nil
}

// HealthStatus returns the health status of all clients
func (p *RPCPool) HealthStatus() []map[string]interface{} {
	p.mu.RLock()
	defer p.mu.RUnlock()

	status := make([]map[string]interface{}, 0, len(p.clients))

	for _, client := range p.clients {
		client.mu.RLock()
		status = append(status, map[string]interface{}{
			"url":                  client.url,
			"healthy":              client.healthy,
			"last_check":           client.lastCheck,
			"consecutive_failures": client.consecutiveFailures,
		})
		client.mu.RUnlock()
	}

	return status
}

// CircuitBreakerState returns the current circuit breaker state
func (p *RPCPool) CircuitBreakerState() gobreaker.State {
	return p.circuitBreaker.State()
}

// logRPCCall logs an RPC call result
func (p *RPCPool) logRPCCall(method string, success bool, errorType RPCErrorType, err error) {
	if p.auditLogger == nil {
		return
	}

	if !success && err != nil {
		record := audit.NewRecord("rpc_call", map[string]interface{}{
			"method":     method,
			"success":    success,
			"error_type": string(errorType),
			"error":      err.Error(),
			"timestamp":  time.Now().UTC(),
		})
		p.auditLogger.Log(record)
	}
}

// logRetry logs a retry attempt
func (p *RPCPool) logRetry(method string, attempt int, errorType RPCErrorType, backoff time.Duration) {
	if p.auditLogger == nil {
		return
	}

	record := audit.NewRecord("rpc_retry", map[string]interface{}{
		"method":     method,
		"attempt":    attempt,
		"error_type": string(errorType),
		"backoff_ms": backoff.Milliseconds(),
		"timestamp":  time.Now().UTC(),
	})
	p.auditLogger.Log(record)
}

// logHealth logs endpoint health status
func (p *RPCPool) logHealth(endpoint string, healthy bool, reason string) {
	if p.auditLogger == nil {
		return
	}

	status := "healthy"
	if !healthy {
		status = "unhealthy"
	}

	record := audit.NewRecord("endpoint_health", map[string]interface{}{
		"endpoint":  endpoint,
		"status":    status,
		"reason":    reason,
		"timestamp": time.Now().UTC(),
	})
	p.auditLogger.Log(record)
}

// ClassifyRPCError classifies an RPC error into specific types
func ClassifyRPCError(err error) RPCErrorType {
	if err == nil {
		return ErrorTypeUnknown
	}

	errStr := err.Error()
	lowerErr := strings.ToLower(errStr)

	switch {
	case strings.Contains(lowerErr, "timeout") ||
		strings.Contains(lowerErr, "context deadline exceeded") ||
		strings.Contains(lowerErr, "timed out") ||
		strings.Contains(lowerErr, "deadline exceeded"):
		return ErrorTypeTimeout

	case strings.Contains(lowerErr, "rate limit") ||
		strings.Contains(lowerErr, "429") ||
		strings.Contains(lowerErr, "too many requests"):
		return ErrorTypeRateLimit

	case strings.Contains(lowerErr, "nonce too low") ||
		strings.Contains(lowerErr, "nonce too high") ||
		strings.Contains(lowerErr, "invalid nonce") ||
		strings.Contains(lowerErr, "replacement transaction underpriced"):
		return ErrorTypeInvalidNonce

	case strings.Contains(lowerErr, "insufficient funds") ||
		strings.Contains(lowerErr, "exceeds balance") ||
		strings.Contains(lowerErr, "not enough funds") ||
		strings.Contains(lowerErr, "insufficient balance"):
		return ErrorTypeInsufficientFunds

	case strings.Contains(lowerErr, "network") ||
		strings.Contains(lowerErr, "connection refused") ||
		strings.Contains(lowerErr, "connection reset") ||
		strings.Contains(lowerErr, "no such host") ||
		strings.Contains(lowerErr, "eof") ||
		strings.Contains(lowerErr, "broken pipe") ||
		strings.Contains(lowerErr, "dial"):
		return ErrorTypeNetwork

	default:
		return ErrorTypeUnknown
	}
}
