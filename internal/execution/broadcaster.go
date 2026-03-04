// Package execution provides transaction broadcasting with retry logic for the arbitrage engine.
// This package handles broadcasting signed transactions to the Polygon network via RPC,
// with exponential backoff for retryable errors and immediate failure for permanent errors.
package execution

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/frn-lucas/poly-bot/internal/audit"
	"github.com/frn-lucas/poly-bot/internal/config"
)

// Broadcaster manages transaction broadcasting to the Polygon network with retry logic.
type Broadcaster struct {
	pool              *RPCPool
	auditLogger       *audit.Logger
	maxRetries        int
	initialRetryDelay time.Duration
	maxRetryDelay     time.Duration
	timeout           time.Duration
}

// NewBroadcaster creates a new transaction broadcaster.
// The timeout parameter controls how long each broadcast attempt waits before timing out.
// This is separate from the retry backoff delays.
func NewBroadcaster(pool *RPCPool, auditLogger *audit.Logger, cfg *config.ExecutionConfig) *Broadcaster {
	timeout := 10 * time.Second // Default per REQ-1.3
	if cfg != nil && cfg.PolyConfirmTimeout > 0 {
		timeout = cfg.PolyConfirmTimeout
	}

	return &Broadcaster{
		pool:              pool,
		auditLogger:       auditLogger,
		maxRetries:        4,  // 1s, 2s, 4s, 8s backoff
		initialRetryDelay: 1 * time.Second,
		maxRetryDelay:     8 * time.Second,
		timeout:           timeout,
	}
}

// Broadcast sends a signed transaction to the Polygon network with retry logic.
// Returns the transaction hash on success or an error on failure.
//
// Retryable errors (timeout, network, rate limit) trigger exponential backoff:
//   - 1st retry: wait 1s
//   - 2nd retry: wait 2s
//   - 3rd retry: wait 4s
//   - 4th retry: wait 8s (max)
//
// Non-retryable errors (invalid nonce, insufficient funds) fail immediately.
func (b *Broadcaster) Broadcast(ctx context.Context, signedTx *types.Transaction) (string, error) {
	if signedTx == nil {
		return "", errors.New("transaction is nil")
	}

	// Serialize transaction to hex
	rawTx, err := signedTx.MarshalBinary()
	if err != nil {
		return "", fmt.Errorf("failed to marshal transaction: %w", err)
	}
	txHex := "0x" + hex.EncodeToString(rawTx)

	// Get transaction hash for audit logging (available before broadcast)
	txHash := signedTx.Hash().Hex()

	var lastErr error

	// Retry loop with exponential backoff
	for attempt := 0; attempt < b.maxRetries; attempt++ {
		// Attempt broadcast
		err := b.attemptBroadcast(ctx, txHex, attempt+1)
		if err == nil {
			// Success - emit audit event and return hash
			b.emitAuditEvent(txHash, "success", attempt+1)
			return txHash, nil
		}
		lastErr = err

		// Classify error
		errType := ClassifyRPCError(err)

		// Check if error is retryable
		if !IsRetryableError(errType) {
			// Non-retryable error - fail immediately
			b.emitAuditEvent("", "failed", attempt+1)
			return "", fmt.Errorf("non-retryable error (%s): %w", errType, err)
		}

		// Retryable error - wait with exponential backoff
		if attempt < b.maxRetries-1 {
			// Calculate delay for next attempt
			delay := b.calculateRetryDelay(attempt + 1)

			// Wait or context cancel
			select {
			case <-time.After(delay):
				// Continue to next attempt
			case <-ctx.Done():
				// Context cancelled
				b.emitAuditEvent("", "cancelled", attempt+1)
				return "", fmt.Errorf("context cancelled during retry: %w", ctx.Err())
			}
		}
	}

	// All retries exhausted
	b.emitAuditEvent("", "exhausted_retries", b.maxRetries)
	return "", fmt.Errorf("broadcast failed after %d attempts: %w", b.maxRetries, lastErr)
}

// attemptBroadcast attempts to broadcast a single transaction with timeout.
func (b *Broadcaster) attemptBroadcast(ctx context.Context, txHex string, attempt int) error {
	// Create context with timeout for this specific attempt
	callCtx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()

	// Call eth_sendRawTransaction
	result, err := b.pool.Call(callCtx, "eth_sendRawTransaction", txHex)
	if err != nil {
		return fmt.Errorf("RPC call failed: %w", err)
	}

	// Parse result - eth_sendRawTransaction returns transaction hash
	txHash, ok := result.(string)
	if !ok || txHash == "" {
		return errors.New("invalid response from eth_sendRawTransaction")
	}

	// Validate transaction hash format (starts with 0x)
	if len(txHash) < 2 || txHash[:2] != "0x" {
		return fmt.Errorf("invalid transaction hash format: %s", txHash)
	}

	return nil
}

// calculateRetryDelay calculates the exponential backoff delay for a given attempt.
// The delay follows the pattern: 1s, 2s, 4s, 8s (capped at maxRetryDelay).
//
// Formula: initialRetryDelay * (2 ^ (attempt - 1))
//
// Examples:
//   - attempt=1: 1s * (2^0) = 1s
//   - attempt=2: 1s * (2^1) = 2s
//   - attempt=3: 1s * (2^2) = 4s
//   - attempt=4: 1s * (2^3) = 8s
//   - attempt=5: still 8s (capped)
func (b *Broadcaster) calculateRetryDelay(attempt int) time.Duration {
	if attempt <= 0 {
		return b.initialRetryDelay
	}

	// Calculate exponential backoff
	delay := b.initialRetryDelay * time.Duration(1<<uint(attempt-1))

	// Cap at max delay
	if delay > b.maxRetryDelay {
		delay = b.maxRetryDelay
	}

	return delay
}

// emitAuditEvent logs an audit event for transaction broadcast attempt.
func (b *Broadcaster) emitAuditEvent(txHash, status string, attempt int) {
	if b.auditLogger == nil {
		return
	}

	event := audit.NewTransactionEvent(
		txHash,
		"eth_sendRawTransaction",
		status,
		map[string]interface{}{
			"attempt":     attempt,
			"max_retries": b.maxRetries,
		},
	)

	b.auditLogger.LogTransaction(event)
}

// BroadcastWithClient broadcasts a transaction using a specific ethclient.
// This bypasses the RPC pool and is intended for testing or special cases.
// Most callers should use Broadcast() instead.
func (b *Broadcaster) BroadcastWithClient(ctx context.Context, client *ethclient.Client, signedTx *types.Transaction) (string, error) {
	if signedTx == nil {
		return "", errors.New("transaction is nil")
	}

	// Create context with timeout
	callCtx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()

	// Broadcast transaction
	err := client.SendTransaction(callCtx, signedTx)
	if err != nil {
		return "", fmt.Errorf("failed to send transaction: %w", err)
	}

	return signedTx.Hash().Hex(), nil
}

// GetRetryConfig returns the current retry configuration.
// Useful for logging and monitoring.
func (b *Broadcaster) GetRetryConfig() (maxRetries int, initialDelay, maxDelay, timeout time.Duration) {
	return b.maxRetries, b.initialRetryDelay, b.maxRetryDelay, b.timeout
}
