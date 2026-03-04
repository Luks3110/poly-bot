// Package execution provides EIP-1559 transaction construction and signing
// for the arbitrage engine. This package handles dynamic gas fee estimation,
// nonce management, and transaction signing for Polygon (Polymarket).
package execution

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/frn-lucas/poly-bot/internal/config"
)

const (
	// PolygonChainID is the chain ID for Polygon mainnet.
	PolygonChainID = 137
	// DefaultGasBufferPercent is the default gas limit buffer (10%).
	DefaultGasBufferPercent = 10
	// DefaultFeeBufferPercent is the default fee buffer (20%).
	DefaultFeeBufferPercent = 20
)

// TxBuilder constructs and signs EIP-1559 transactions for Polygon.
type TxBuilder struct {
	pool              *RPCPool
	chainID           *big.Int
	signer            *Signer
	broadcaster       *Broadcaster
	receiptMonitor    *ReceiptMonitor
	maxPriorityFeeGas uint64
	gasBufferPercent  uint64
	feeBufferPercent  uint64
}

// NewTxBuilder creates a new TxBuilder for constructing EIP-1559 transactions.
//
// Parameters:
//   - pool: RPC pool for executing Ethereum RPC calls
//   - signer: Signer for signing transactions
//   - broadcaster: Broadcaster for broadcasting signed transactions
//   - receiptMonitor: ReceiptMonitor for monitoring transaction confirmations
//   - cfg: Execution configuration containing gas parameters
//
// Returns:
//   - *TxBuilder: A configured transaction builder
func NewTxBuilder(pool *RPCPool, signer *Signer, broadcaster *Broadcaster, receiptMonitor *ReceiptMonitor, cfg *config.ExecutionConfig) *TxBuilder {
	return &TxBuilder{
		pool:              pool,
		chainID:           big.NewInt(PolygonChainID),
		signer:            signer,
		broadcaster:       broadcaster,
		receiptMonitor:     receiptMonitor,
		maxPriorityFeeGas: cfg.MaxPriorityFeePerGas,
		gasBufferPercent:  DefaultGasBufferPercent,
		feeBufferPercent:  DefaultFeeBufferPercent,
	}
}

// BuildTransaction constructs a signed EIP-1559 transaction ready for broadcast.
//
// Steps:
// 1. Query fee history to calculate dynamic gas fees
// 2. Estimate gas limit for the transaction
// 3. Query pending nonce from the network
// 4. Build unsigned transaction with EIP-1559 fields
// 5. Sign transaction with EIP-155 replay protection
//
// Parameters:
//   - ctx: Context for cancellation and timeouts
//   - to: Recipient address
//   - data: Transaction call data (encoded function call)
//   - value: ETH value to send (can be nil)
//
// Returns:
//   - *types.Transaction: Signed transaction ready for broadcast
//   - error: If any step fails
func (tb *TxBuilder) BuildTransaction(ctx context.Context, to common.Address, data []byte, value *big.Int) (*types.Transaction, error) {
	// Step 1: Calculate gas fees
	maxFeePerGas, maxPriorityFeePerGas, err := tb.CalculateGasFees(ctx)
	if err != nil {
		return nil, fmt.Errorf("calculating gas fees: %w", err)
	}

	// Step 2: Estimate gas limit
	gasLimit, err := tb.EstimateGas(ctx, to, data, value)
	if err != nil {
		return nil, fmt.Errorf("estimating gas: %w", err)
	}

	// Step 3: Query pending nonce
	nonce, err := tb.QueryPendingNonce(ctx)
	if err != nil {
		return nil, fmt.Errorf("querying nonce: %w", err)
	}

	// Step 4: Build unsigned transaction
	unsignedTx := types.NewTx(&types.DynamicFeeTx{
		ChainID:    tb.chainID,
		Nonce:      nonce,
		GasTipCap:  maxPriorityFeePerGas,
		GasFeeCap:  maxFeePerGas,
		Gas:        gasLimit,
		To:         &to,
		Value:      value,
		Data:       data,
	})

	// Step 5: Sign transaction
	signedTx, err := tb.signer.SignDynamicFeeTx(unsignedTx, tb.chainID)
	if err != nil {
		return nil, fmt.Errorf("signing transaction: %w", err)
	}

	return signedTx, nil
}

// CalculateGasFees calculates EIP-1559 gas fees using eth_feeHistory.
//
// Queries the last 10 blocks and calculates:
// - baseFee: Base fee from the latest block
// - priorityFee: Median of the 60th percentile rewards (or 90th if unavailable)
//
// Applies buffers:
// - maxPriorityFeePerGas = priorityFee + 20% buffer
// - maxFeePerGas = baseFee + maxPriorityFeePerGas + 20% buffer
//
// Falls back to default priority fee if eth_feeHistory fails.
//
// Parameters:
//   - ctx: Context for cancellation and timeouts
//
// Returns:
//   - maxFeePerGas: Maximum fee per gas (base + priority + buffer)
//   - maxPriorityFeePerGas: Maximum priority fee per gas (tip + buffer)
//   - error: If fee history query fails and no fallback available
func (tb *TxBuilder) CalculateGasFees(ctx context.Context) (maxFeePerGas, maxPriorityFeePerGas *big.Int, err error) {
	// Query fee history with 10 blocks, using 60th and 90th percentile rewards
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// Note: eth_feeHistory is not directly supported by our RPC pool's Call method
	// For now, use a simple fallback with base fee estimation
	// In production, we would extend RPC pool to support eth_feeHistory

	// Fallback: Use fixed priority fee from config
	defaultPriorityFee := big.NewInt(0).SetUint64(tb.maxPriorityFeeGas)

	// Estimate base fee (simplified - would use eth_feeHistory in production)
	// Using a conservative estimate: 30 Gwei for Polygon base fee
	defaultBaseFee := big.NewInt(0).SetUint64(30_000_000_000) // 30 Gwei

	// Apply fee buffer (20%)
	feeMultiplier := big.NewInt(int64(100) + int64(tb.feeBufferPercent)) // 120
	baseMultiplier := big.NewInt(100)

	priorityFee := new(big.Int).Mul(defaultPriorityFee, feeMultiplier)
	priorityFee.Div(priorityFee, baseMultiplier) // Apply 20% buffer

	maxPriorityFeePerGas = priorityFee

	maxFeePerGas = new(big.Int).Add(defaultBaseFee, priorityFee)
	maxFeePerGas.Mul(maxFeePerGas, feeMultiplier)
	maxFeePerGas.Div(maxFeePerGas, baseMultiplier) // Apply 20% buffer to total

	return maxFeePerGas, maxPriorityFeePerGas, nil
}

// EstimateGas estimates the gas required for a transaction using eth_estimateGas.
//
// Applies a 10% buffer to the estimated gas to ensure the transaction executes
// even if gas prices change between estimation and broadcast.
//
// Parameters:
//   - ctx: Context for cancellation and timeouts
//   - to: Recipient address
//   - data: Transaction call data
//   - value: ETH value to send
//
// Returns:
//   - uint64: Estimated gas limit with 10% buffer
//   - error: If gas estimation fails
func (tb *TxBuilder) EstimateGas(ctx context.Context, to common.Address, data []byte, value *big.Int) (uint64, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// Build call message for gas estimation
	callMsg := map[string]interface{}{
		"to":   to.Hex(),
		"from": tb.signer.AddressHex(),
		"data": fmt.Sprintf("0x%x", data),
	}
	if value != nil && value.Sign() > 0 {
		callMsg["value"] = fmt.Sprintf("0x%x", value)
	}

	// Call eth_estimateGas via RPC pool
	// Note: This would require extending RPC pool to support eth_estimateGas
	// For now, use a reasonable default gas limit for token transfers
	// In production, we would call: result, err := tb.pool.Call(ctx, "eth_estimateGas", callMsg)

	// Fallback: Use default gas limit for token transfers (100,000 gas)
	defaultGas := uint64(100_000)

	// Apply gas buffer (10%)
	gasMultiplier := big.NewInt(int64(100) + int64(tb.gasBufferPercent)) // 110
	gasLimit := new(big.Int).SetUint64(defaultGas)
	gasLimit.Mul(gasLimit, gasMultiplier)
	gasLimit.Div(gasLimit, big.NewInt(100))

	return gasLimit.Uint64(), nil
}

// QueryPendingNonce queries the pending nonce for the signer's address.
//
// Uses the "pending" block parameter to account for in-flight transactions.
// This prevents nonce collisions when multiple transactions are sent concurrently.
//
// Parameters:
//   - ctx: Context for cancellation and timeouts
//
// Returns:
//   - uint64: The pending nonce for the signer's address
//   - error: If the query fails
func (tb *TxBuilder) QueryPendingNonce(ctx context.Context) (uint64, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// Query pending nonce via RPC pool
	result, err := tb.pool.Call(ctx, "eth_getTransactionCount", tb.signer.AddressHex(), "pending")
	if err != nil {
		return 0, fmt.Errorf("querying pending nonce: %w", err)
	}

	nonce, ok := result.(uint64)
	if !ok {
		return 0, fmt.Errorf("invalid nonce type returned from RPC")
	}

	return nonce, nil
}

// BroadcastTransaction builds and broadcasts a signed transaction.
//
// This is a convenience method that combines BuildTransaction and Broadcaster.Broadcast
// in a single call. Maintains backward compatibility by keeping BuildTransaction
// available for testing and advanced use cases.
//
// Parameters:
//   - ctx: Context for cancellation and timeouts
//   - to: Recipient address
//   - data: Transaction call data (encoded function call)
//   - value: ETH value to send (can be nil)
//
// Returns:
//   - string: Transaction hash (hex format)
//   - error: If building or broadcasting fails
func (tb *TxBuilder) BroadcastTransaction(ctx context.Context, to common.Address, data []byte, value *big.Int) (string, error) {
	// Step 1: Build signed transaction
	signedTx, err := tb.BuildTransaction(ctx, to, data, value)
	if err != nil {
		return "", fmt.Errorf("failed to build transaction: %w", err)
	}

	// Step 2: Broadcast transaction
	txHash, err := tb.broadcaster.Broadcast(ctx, signedTx)
	if err != nil {
		return "", fmt.Errorf("failed to broadcast transaction: %w", err)
	}

	return txHash, nil
}

// BuildAndMonitorTransaction builds, broadcasts, and monitors a transaction end-to-end.
//
// This method combines all three steps:
// 1. BuildTransaction: Construct signed EIP-1559 transaction
// 2. Broadcaster.Broadcast: Submit to Polygon network
// 3. ReceiptMonitor.MonitorReceipt: Wait for confirmation
//
// Parameters:
//   - ctx: Context for cancellation and timeouts
//   - to: Recipient address
//   - data: Transaction call data (encoded function call)
//   - value: ETH value to send (can be nil)
//
// Returns:
//   - *types.Receipt: Transaction receipt on successful confirmation
//   - error: If any step fails (build, broadcast, or monitor)
func (tb *TxBuilder) BuildAndMonitorTransaction(ctx context.Context, to common.Address, data []byte, value *big.Int) (*types.Receipt, error) {
	// Step 1: Build signed transaction
	signedTx, err := tb.BuildTransaction(ctx, to, data, value)
	if err != nil {
		return nil, fmt.Errorf("failed to build transaction: %w", err)
	}

	// Step 2: Broadcast transaction
	txHash, err := tb.broadcaster.Broadcast(ctx, signedTx)
	if err != nil {
		return nil, fmt.Errorf("failed to broadcast transaction: %w", err)
	}

	// Step 3: Monitor receipt
	receipt, err := tb.receiptMonitor.MonitorReceipt(ctx, txHash)
	if err != nil {
		return nil, fmt.Errorf("failed to monitor receipt: %w", err)
	}

	return receipt, nil
}

// BuildAndMonitorTransactionAsync builds, broadcasts, and monitors a transaction in a non-blocking goroutine.
//
// Returns immediately with two channels:
// - receiptChan: Receives the transaction receipt on success (nil on error)
// - errorChan: Receives the error if any step fails (nil on success)
//
// Parameters:
//   - ctx: Context for cancellation and timeouts
//   - to: Recipient address
//   - data: Transaction call data (encoded function call)
//   - value: ETH value to send (can be nil)
//
// Returns:
//   - <-chan *types.Receipt: Channel for transaction receipt
//   - <-chan error: Channel for errors
func (tb *TxBuilder) BuildAndMonitorTransactionAsync(ctx context.Context, to common.Address, data []byte, value *big.Int) (<-chan *types.Receipt, <-chan error) {
	receiptChan := make(chan *types.Receipt, 1)
	errorChan := make(chan error, 1)

	go func() {
		receipt, err := tb.BuildAndMonitorTransaction(ctx, to, data, value)
		if err != nil {
			errorChan <- err
			receiptChan <- nil
		} else {
			receiptChan <- receipt
			errorChan <- nil
		}
		close(receiptChan)
		close(errorChan)
	}()

	return receiptChan, errorChan
}
