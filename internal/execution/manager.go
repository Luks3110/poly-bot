package execution

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/frn-lucas/poly-bot/internal/audit"
	"github.com/frn-lucas/poly-bot/internal/config"
	"github.com/frn-lucas/poly-bot/internal/domain"
	"github.com/frn-lucas/poly-bot/internal/risk"
)

// executionCounter provides unique execution IDs even within the same millisecond.
var executionCounter uint64

// Execution status for pre-flight rejections.
// This is local to the manager since it's not part of the standard execution flow.
const executionStatusRejected = "rejected"

// Execution status for pending execution (pre-flight passed, but execution not implemented).
const executionStatusPending = "pending"

// Manager handles execution of arbitrage opportunities with pre-flight checks.
// It validates that the circuit breaker is healthy and position limits allow
// the trade before proceeding with execution.
type Manager struct {
	cfg       *config.ExecutionConfig
	circuit   *risk.CircuitBreaker
	positions *risk.PositionTracker
	audit     *audit.Logger
}

// NewManager creates a new execution Manager.
//
// Parameters:
//   - cfg: Execution configuration (timeouts, etc.)
//   - circuit: Circuit breaker for system health checks
//   - positions: Position tracker for limit enforcement
//   - audit: Audit logger for recording execution decisions
//
// Returns a configured Manager ready to process opportunities.
func NewManager(
	cfg *config.ExecutionConfig,
	circuit *risk.CircuitBreaker,
	positions *risk.PositionTracker,
	audit *audit.Logger,
) *Manager {
	return &Manager{
		cfg:       cfg,
		circuit:   circuit,
		positions: positions,
		audit:     audit,
	}
}

// Execute processes an arbitrage opportunity through pre-flight checks.
// If checks pass, the opportunity is accepted for execution.
//
// Pre-flight checks:
//  1. Circuit breaker health - rejects if circuit is tripped
//  2. Position limits - rejects if trade would exceed limits
//
// The context can be used for cancellation, though pre-flight checks
// are fast and typically don't block.
//
// Parameters:
//   - ctx: Context for cancellation (reserved for future use)
//   - opp: The opportunity to execute
//
// Returns an Execution struct with the result. The Status field will be:
//   - "rejected" if pre-flight checks fail
//   - "pending" if checks pass (actual execution not yet implemented)
func (m *Manager) Execute(ctx context.Context, opp domain.Opportunity) domain.Execution {
	exec := domain.Execution{
		ID:            generateExecutionID(),
		OpportunityID: opp.ID,
		Timestamp:     time.Now().UTC(),
	}

	// Pre-flight check 1: Circuit breaker health
	if err := m.circuit.Check(); err != nil {
		exec.Status = executionStatusRejected
		exec.Error = "circuit breaker tripped: " + err.Error()
		m.logExecution(exec)
		return exec
	}

	// Pre-flight check 2: Position limits
	// Use the opportunity's market ID (from the pair) and max size
	marketID := m.getMarketID(opp)
	if err := m.positions.CheckPosition(marketID, opp.MaxSize); err != nil {
		exec.Status = executionStatusRejected
		exec.Error = "position limit exceeded: " + err.Error()
		m.logExecution(exec)
		return exec
	}

	// Pre-flight checks passed - record the position to prevent over-allocation
	// This reserves the position before actual execution completes.
	// Note: In production, this should use a two-phase commit pattern where
	// the position is reserved here and confirmed/released after execution.
	m.positions.AddPosition(marketID, opp.MaxSize)

	// Actual execution is not implemented yet, return pending status
	exec.Status = executionStatusPending
	m.logExecution(exec)

	return exec
}

// getMarketID extracts a market identifier from the opportunity.
// Uses the opportunity's pair info if available, falls back to ID.
func (m *Manager) getMarketID(opp domain.Opportunity) string {
	if opp.Pair != nil && opp.Pair.PolymarketID != "" {
		return opp.Pair.PolymarketID
	}
	// Fallback to opportunity ID if no pair info
	return opp.ID
}

// logExecution sends an execution record to the audit logger.
// Silently ignores logging failures (non-blocking).
func (m *Manager) logExecution(exec domain.Execution) {
	if m.audit != nil {
		m.audit.LogExecution(exec)
	}
}

// generateExecutionID creates a unique execution identifier.
// Uses timestamp with atomic counter to prevent collisions under high load.
func generateExecutionID() string {
	counter := atomic.AddUint64(&executionCounter, 1)
	return fmt.Sprintf("exec-%s-%d", time.Now().UTC().Format("20060102-150405.000"), counter)
}
