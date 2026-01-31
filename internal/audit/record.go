// Package audit provides async JSONL audit logging for the arbitrage engine.
// Records are buffered and batch-written to daily rotating files for efficient,
// non-blocking audit trail capture.
package audit

import (
	"time"
)

// Record type constants for audit entries.
const (
	RecordTypeTick         = "tick"
	RecordTypeOpportunity  = "opportunity"
	RecordTypeExecution    = "execution"
	RecordTypeCircuitBreak = "circuit_break"
)

// Record wraps any auditable event with metadata for JSONL output.
// The Payload field contains the actual domain object being logged.
type Record struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Payload   any       `json:"payload"`
}

// NewRecord creates an audit record with the current UTC timestamp.
func NewRecord(recordType string, payload any) Record {
	return Record{
		Type:      recordType,
		Timestamp: time.Now().UTC(),
		Payload:   payload,
	}
}

// CircuitBreakEvent represents a circuit breaker state change.
// This is a dedicated audit record for tracking protective actions.
type CircuitBreakEvent struct {
	Reason      string    `json:"reason"`
	Component   string    `json:"component"`
	State       string    `json:"state"` // "open", "closed", "half-open"
	TriggeredBy string    `json:"triggered_by,omitempty"`
	Timestamp   time.Time `json:"timestamp"`
}

// NewCircuitBreakEvent creates a circuit break event with the current UTC timestamp.
func NewCircuitBreakEvent(reason, component, state string) CircuitBreakEvent {
	return CircuitBreakEvent{
		Reason:    reason,
		Component: component,
		State:     state,
		Timestamp: time.Now().UTC(),
	}
}
