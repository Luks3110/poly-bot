package risk

import (
	"sync"
	"time"

	"github.com/frn-lucas/poly-bot/internal/audit"
	"github.com/frn-lucas/poly-bot/internal/config"
)

// CircuitBreaker state constants.
const (
	StateHealthy = "healthy"
	StateTripped = "tripped"
)

// Trip reason constants.
const (
	ReasonLatencySpike       = "latency_spike"
	ReasonConsecutiveFailure = "consecutive_failures"
	ReasonSessionDrawdown    = "session_drawdown"
	ReasonManual             = "manual"
)

// latencyEntry stores a latency measurement with timestamp for rolling window.
type latencyEntry struct {
	duration  time.Duration
	timestamp time.Time
}

// CircuitBreaker monitors system health and trips under adverse conditions.
// Conditions that cause a trip:
// - Latency exceeding threshold in 10s rolling window
// - 3 consecutive execution failures
// - Session P&L drawdown exceeding limit
//
// All operations are thread-safe using sync.RWMutex.
type CircuitBreaker struct {
	mu sync.RWMutex

	// Configuration thresholds
	maxLatency           time.Duration
	maxConsecutiveFails  int
	sessionLossLimit     float64
	latencyWindowSize    time.Duration

	// State
	state      string
	tripReason string
	trippedAt  time.Time

	// Latency tracking (10s rolling window)
	latencies []latencyEntry

	// Failure tracking (consecutive)
	consecutiveFailures int

	// P&L tracking (drawdown from session peak)
	sessionPnL     float64 // Current cumulative P&L
	sessionPeakPnL float64 // Highest P&L reached during session

	// Audit logger for emitting circuit break events
	auditLogger *audit.Logger

	// Clock function for testing (defaults to time.Now)
	nowFunc func() time.Time
}

// NewCircuitBreaker creates a new CircuitBreaker with configuration.
func NewCircuitBreaker(riskCfg config.RiskConfig, cbCfg config.CircuitBreakerConfig, auditLogger *audit.Logger) *CircuitBreaker {
	return &CircuitBreaker{
		maxLatency:          time.Duration(cbCfg.MaxLatencyMs) * time.Millisecond,
		maxConsecutiveFails: cbCfg.MaxConsecutiveFailures,
		sessionLossLimit:    riskCfg.SessionLossLimit,
		latencyWindowSize:   10 * time.Second,
		state:               StateHealthy,
		latencies:           make([]latencyEntry, 0, 100),
		auditLogger:         auditLogger,
		nowFunc:             time.Now,
	}
}

// RecordLatency records a latency measurement and checks for threshold breach.
// If latency exceeds the threshold within the rolling window, the breaker trips.
func (cb *CircuitBreaker) RecordLatency(d time.Duration) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state == StateTripped {
		return
	}

	now := cb.now()

	// Add new entry
	cb.latencies = append(cb.latencies, latencyEntry{
		duration:  d,
		timestamp: now,
	})

	// Prune old entries outside the window
	cb.pruneLatencies(now)

	// Check if this latency exceeds threshold
	if d > cb.maxLatency {
		cb.tripUnlocked(ReasonLatencySpike)
	}
}

// RecordFailure records an execution failure.
// Increments the consecutive failure count and trips if threshold is reached.
func (cb *CircuitBreaker) RecordFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state == StateTripped {
		return
	}

	cb.consecutiveFailures++

	if cb.consecutiveFailures >= cb.maxConsecutiveFails {
		cb.tripUnlocked(ReasonConsecutiveFailure)
	}
}

// RecordSuccess records a successful execution.
// Resets the consecutive failure count.
func (cb *CircuitBreaker) RecordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.consecutiveFailures = 0
}

// RecordPnL records a P&L amount for the session.
// Tracks cumulative P&L and drawdown from peak. Trips if drawdown exceeds limit.
func (cb *CircuitBreaker) RecordPnL(amount float64) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state == StateTripped {
		return
	}

	// Update cumulative P&L
	cb.sessionPnL += amount

	// Update peak if we have a new high
	if cb.sessionPnL > cb.sessionPeakPnL {
		cb.sessionPeakPnL = cb.sessionPnL
	}

	// Calculate drawdown from peak
	drawdown := cb.sessionPeakPnL - cb.sessionPnL

	// Trip if drawdown exceeds limit
	if drawdown >= cb.sessionLossLimit {
		cb.tripUnlocked(ReasonSessionDrawdown)
	}
}

// IsHealthy returns true if the circuit breaker is not tripped.
func (cb *CircuitBreaker) IsHealthy() bool {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state == StateHealthy
}

// State returns the current state of the circuit breaker.
func (cb *CircuitBreaker) State() string {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}

// TripReason returns the reason for the current trip, or empty if healthy.
func (cb *CircuitBreaker) TripReason() string {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.tripReason
}

// TrippedAt returns the time when the breaker was tripped, or zero time if healthy.
func (cb *CircuitBreaker) TrippedAt() time.Time {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.trippedAt
}

// Trip manually trips the circuit breaker with a given reason.
func (cb *CircuitBreaker) Trip(reason string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.tripUnlocked(reason)
}

// tripUnlocked trips the circuit breaker. Caller must hold the lock.
func (cb *CircuitBreaker) tripUnlocked(reason string) {
	if cb.state == StateTripped {
		return
	}

	cb.state = StateTripped
	cb.tripReason = reason
	cb.trippedAt = cb.now()

	// Emit audit event
	if cb.auditLogger != nil {
		event := audit.NewCircuitBreakEvent(reason, "circuit_breaker", "open")
		cb.auditLogger.LogCircuitBreak(event)
	}
}

// Reset manually resets the circuit breaker to healthy state.
// This should only be called after manual investigation of the trip cause.
func (cb *CircuitBreaker) Reset() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.state = StateHealthy
	cb.tripReason = ""
	cb.trippedAt = time.Time{}
	cb.consecutiveFailures = 0
	cb.latencies = cb.latencies[:0]
	// Note: P&L is NOT reset - session drawdown tracking continues

	// Emit audit event
	if cb.auditLogger != nil {
		event := audit.NewCircuitBreakEvent("manual_reset", "circuit_breaker", "closed")
		cb.auditLogger.LogCircuitBreak(event)
	}
}

// ResetSession resets both the circuit breaker and session P&L tracking.
// Use this when starting a new trading session.
func (cb *CircuitBreaker) ResetSession() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.state = StateHealthy
	cb.tripReason = ""
	cb.trippedAt = time.Time{}
	cb.consecutiveFailures = 0
	cb.latencies = cb.latencies[:0]
	cb.sessionPnL = 0
	cb.sessionPeakPnL = 0

	// Emit audit event
	if cb.auditLogger != nil {
		event := audit.NewCircuitBreakEvent("session_reset", "circuit_breaker", "closed")
		cb.auditLogger.LogCircuitBreak(event)
	}
}

// Stats returns current circuit breaker statistics.
func (cb *CircuitBreaker) Stats() CircuitBreakerStats {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	now := cb.now()
	cb.pruneLatenciesReadOnly(now)

	var avgLatency time.Duration
	var maxObservedLatency time.Duration
	if len(cb.latencies) > 0 {
		var total time.Duration
		for _, entry := range cb.latencies {
			total += entry.duration
			if entry.duration > maxObservedLatency {
				maxObservedLatency = entry.duration
			}
		}
		avgLatency = total / time.Duration(len(cb.latencies))
	}

	return CircuitBreakerStats{
		State:               cb.state,
		TripReason:          cb.tripReason,
		TrippedAt:           cb.trippedAt,
		ConsecutiveFailures: cb.consecutiveFailures,
		SessionPnL:          cb.sessionPnL,
		SessionPeakPnL:      cb.sessionPeakPnL,
		SessionDrawdown:     cb.sessionPeakPnL - cb.sessionPnL,
		LatencyCount:        len(cb.latencies),
		AvgLatency:          avgLatency,
		MaxLatency:          maxObservedLatency,
	}
}

// CircuitBreakerStats holds a snapshot of circuit breaker state.
type CircuitBreakerStats struct {
	State               string
	TripReason          string
	TrippedAt           time.Time
	ConsecutiveFailures int
	SessionPnL          float64
	SessionPeakPnL      float64
	SessionDrawdown     float64
	LatencyCount        int
	AvgLatency          time.Duration
	MaxLatency          time.Duration
}

// pruneLatencies removes latency entries outside the rolling window.
// Caller must hold the write lock.
func (cb *CircuitBreaker) pruneLatencies(now time.Time) {
	cutoff := now.Add(-cb.latencyWindowSize)

	// Find first entry within window
	i := 0
	for i < len(cb.latencies) && cb.latencies[i].timestamp.Before(cutoff) {
		i++
	}

	if i > 0 {
		// Shift entries to remove old ones
		copy(cb.latencies, cb.latencies[i:])
		cb.latencies = cb.latencies[:len(cb.latencies)-i]
	}
}

// pruneLatenciesReadOnly is a read-only version that doesn't modify the slice.
// Used by Stats() when only holding RLock.
func (cb *CircuitBreaker) pruneLatenciesReadOnly(now time.Time) []latencyEntry {
	cutoff := now.Add(-cb.latencyWindowSize)

	for i, entry := range cb.latencies {
		if !entry.timestamp.Before(cutoff) {
			return cb.latencies[i:]
		}
	}
	return nil
}

// now returns the current time using the configured clock function.
func (cb *CircuitBreaker) now() time.Time {
	if cb.nowFunc != nil {
		return cb.nowFunc()
	}
	return time.Now()
}

// SetNowFunc sets a custom time function for testing.
func (cb *CircuitBreaker) SetNowFunc(f func() time.Time) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.nowFunc = f
}

// Check is a convenience method that returns an error if the breaker is tripped.
func (cb *CircuitBreaker) Check() error {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	if cb.state == StateTripped {
		return &CircuitBreakerError{
			Reason:    cb.tripReason,
			TrippedAt: cb.trippedAt,
		}
	}
	return nil
}

// CircuitBreakerError is returned when operations are attempted while tripped.
type CircuitBreakerError struct {
	Reason    string
	TrippedAt time.Time
}

func (e *CircuitBreakerError) Error() string {
	return "circuit breaker tripped: " + e.Reason
}
