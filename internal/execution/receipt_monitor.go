// Package execution provides transaction receipt monitoring with polling and timeout handling.
// This package handles tracking transaction confirmations via eth_getTransactionReceipt RPC calls,
// parsing receipt status, and emitting audit events for transaction lifecycle tracking.
package execution

import (
	"context"
	"fmt"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/frn-lucas/poly-bot/internal/audit"
	"github.com/frn-lucas/poly-bot/internal/config"
)

// DefaultReceiptPollInterval is the default interval between receipt polls (2 seconds per REQ-1.5).
const DefaultReceiptPollInterval = 2 * time.Second

// receiptRPCClient is an interface for making RPC calls.
// This allows mocking in tests without requiring concrete RPCPool.
type receiptRPCClient interface {
	Call(ctx context.Context, method string, args ...interface{}) (interface{}, error)
}

// Ensure *RPCPool implements the receiptRPCClient interface.
var _ receiptRPCClient = (*RPCPool)(nil)

// ReceiptMonitor tracks transaction confirmations via eth_getTransactionReceipt polling.
type ReceiptMonitor struct {
	pool              receiptRPCClient
	auditLogger       auditLogger
	balanceQuerier    *USDCBalanceQuerier
	pollInterval      time.Duration
	timeout           time.Duration
}

// auditLogger is an interface for audit logging.
type auditLogger interface {
	Log(record audit.Record) bool
}

// Ensure *audit.Logger implements the auditLogger interface.
var _ auditLogger = (*audit.Logger)(nil)

// NewReceiptMonitor creates a new transaction receipt monitor.
// Polls eth_getTransactionReceipt every pollInterval (default: 2s) and times out after timeout (default: 30s).
func NewReceiptMonitor(pool *RPCPool, auditLogger auditLogger, balanceQuerier *USDCBalanceQuerier, cfg *config.ExecutionConfig) *ReceiptMonitor {
	pollInterval := DefaultReceiptPollInterval
	timeout := config.DefaultPolyConfirmTimeout

	if cfg != nil {
		if cfg.PolyConfirmTimeout > 0 {
			timeout = cfg.PolyConfirmTimeout
		}
	}

	return &ReceiptMonitor{
		pool:            pool,
		auditLogger:     auditLogger,
		balanceQuerier:  balanceQuerier,
		pollInterval:    pollInterval,
		timeout:         timeout,
	}
}

// MonitorReceipt polls for a transaction receipt every 2 seconds until:
// - Receipt is found (returns receipt, nil)
// - Receipt status is failed (returns receipt, error)
// - Timeout is reached (returns nil, timeout error)
// - Context is cancelled (returns nil, context error)
func (m *ReceiptMonitor) MonitorReceipt(ctx context.Context, txHash string) (*types.Receipt, error) {
	// Parse transaction hash
	hash, err := parseTxHash(txHash)
	if err != nil {
		return nil, fmt.Errorf("invalid transaction hash: %w", err)
	}

	// Poll for receipt with timeout
	ticker := time.NewTicker(m.pollInterval)
	defer ticker.Stop()

	timeoutTimer := time.NewTimer(m.timeout)
	defer timeoutTimer.Stop()

	for {
		select {
		case <-ticker.C:
			// Query receipt from RPC pool
			receipt, err := m.queryReceipt(ctx, hash)
			if err != nil {
				// RPC error - return immediately (don't retry)
				return nil, fmt.Errorf("failed to query receipt: %w", err)
			}

			if receipt != nil {
				// Receipt found - check status
				if receipt.Status == types.ReceiptStatusSuccessful {
					// Invalidate USDC balance cache on new block
					if m.balanceQuerier != nil && receipt.BlockNumber != nil {
						m.balanceQuerier.InvalidateCache(receipt.BlockNumber.Uint64())
					}
					m.emitAuditEvent(txHash, "confirmed", receipt)
					return receipt, nil
				} else if receipt.Status == types.ReceiptStatusFailed {
					m.emitAuditEvent(txHash, "failed", receipt)
					return receipt, fmt.Errorf("transaction failed with status 0x0")
				}
			}

			// Receipt not yet available (pending transaction) - continue polling

		case <-timeoutTimer.C:
			// Timeout exceeded
			m.emitAuditEvent(txHash, "timeout", nil)
			return nil, fmt.Errorf("receipt timeout after %s", m.timeout)

		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// queryReceipt queries eth_getTransactionReceipt from the RPC pool.
// Returns nil receipt if not available yet (pending transaction).
func (m *ReceiptMonitor) queryReceipt(ctx context.Context, txHash common.Hash) (*types.Receipt, error) {
	result, err := m.pool.Call(ctx, "eth_getTransactionReceipt", txHash.Hex())
	if err != nil {
		// Return error if RPC call failed
		return nil, err
	}

	// Check if result is nil (pending transaction)
	if result == nil {
		return nil, nil
	}

	// Type assert to *types.Receipt
	receipt, ok := result.(*types.Receipt)
	if !ok {
		return nil, fmt.Errorf("unexpected receipt type: %T", result)
	}

	return receipt, nil
}

// emitAuditEvent logs a transaction receipt event to the audit logger.
func (m *ReceiptMonitor) emitAuditEvent(txHash, status string, receipt *types.Receipt) {
	if m.auditLogger == nil {
		return
	}

	payload := map[string]interface{}{
		"tx_hash": txHash,
		"status":  status,
		"method":  "eth_getTransactionReceipt",
	}

	if receipt != nil {
		if receipt.BlockNumber != nil {
			payload["block_number"] = receipt.BlockNumber.Uint64()
		}
		payload["gas_used"] = receipt.GasUsed
		payload["tx_status"] = fmt.Sprintf("0x%x", receipt.Status)
	}

	m.auditLogger.Log(audit.NewRecord(audit.RecordTypeExecution, payload))
}

// parseTxHash parses a transaction hash string to common.Hash.
func parseTxHash(txHash string) (common.Hash, error) {
	hash := common.HexToHash(txHash)
	if (hash == common.Hash{}) {
		return common.Hash{}, fmt.Errorf("invalid transaction hash format: %s", txHash)
	}
	return hash, nil
}

// MonitorReceiptAsync monitors a transaction receipt in a non-blocking goroutine.
// Returns immediately with a result channel that will receive the receipt when available.
//
// Parameters:
//   - ctx: Context for cancellation and timeouts
//   - txHash: Transaction hash to monitor
//
// Returns:
//   - <-chan *types.Receipt: Channel that will receive the receipt (nil on error)
func (m *ReceiptMonitor) MonitorReceiptAsync(ctx context.Context, txHash string) <-chan *types.Receipt {
	resultChan := make(chan *types.Receipt, 1)

	go func() {
		receipt, err := m.MonitorReceipt(ctx, txHash)
		if err != nil {
			// Log error but don't send nil receipt
			// Caller can check for nil or timeout
		}
		resultChan <- receipt
		close(resultChan)
	}()

	return resultChan
}
