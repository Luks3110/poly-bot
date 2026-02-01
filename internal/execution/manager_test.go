package execution

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/frn-lucas/poly-bot/internal/audit"
	"github.com/frn-lucas/poly-bot/internal/config"
	"github.com/frn-lucas/poly-bot/internal/domain"
	"github.com/frn-lucas/poly-bot/internal/risk"
)

// testConfig returns a minimal config for testing.
func testConfig() (*config.ExecutionConfig, config.RiskConfig, config.CircuitBreakerConfig) {
	execCfg := &config.ExecutionConfig{
		PolyConfirmTimeout:   30 * time.Second,
		KalshiConfirmTimeout: 5 * time.Second,
	}

	riskCfg := config.RiskConfig{
		MaxPositionPerMarket: 1000.0,
		MaxGlobalExposure:    10000.0,
		MinSpreadPct:         3.5,
		SessionLossLimit:     500.0,
	}

	cbCfg := config.CircuitBreakerConfig{
		MaxLatencyMs:           200,
		MaxConsecutiveFailures: 3,
	}

	return execCfg, riskCfg, cbCfg
}

// testOpportunity returns a valid test opportunity.
func testOpportunity(marketID string, size float64) domain.Opportunity {
	return domain.Opportunity{
		ID:   "test-opp-123",
		Type: domain.OpportunityTypeCrossVenue,
		Pair: &domain.MarketPair{
			PolymarketID: marketID,
			KalshiTicker: "kalshi-" + marketID,
			Label:        "Test Market",
		},
		BuyVenue:   domain.ExchangePolymarket,
		BuyPrice:   0.45,
		SellVenue:  domain.ExchangeKalshi,
		SellPrice:  0.50,
		Spread:     0.05,
		MaxSize:    size,
		DetectedAt: time.Now().UTC(),
	}
}

// setupTestAuditLogger creates a test audit logger with a temp directory.
func setupTestAuditLogger(t *testing.T) (*audit.Logger, func()) {
	t.Helper()

	tmpDir, err := os.MkdirTemp("", "manager-test-audit-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}

	cfg := audit.Config{
		Dir:           tmpDir,
		BufferSize:    100,
		FlushInterval: 10 * time.Millisecond,
		FlushCount:    10,
	}

	logger, err := audit.New(cfg)
	if err != nil {
		os.RemoveAll(tmpDir)
		t.Fatalf("failed to create audit logger: %v", err)
	}

	cleanup := func() {
		logger.Close()
		os.RemoveAll(tmpDir)
	}

	return logger, cleanup
}

func TestExecutionManager_RejectsWhenCircuitBroken(t *testing.T) {
	execCfg, riskCfg, cbCfg := testConfig()
	auditLogger, cleanup := setupTestAuditLogger(t)
	defer cleanup()

	circuit := risk.NewCircuitBreaker(riskCfg, cbCfg, auditLogger)
	positions := risk.NewPositionTracker(riskCfg)
	manager := NewManager(execCfg, circuit, positions, auditLogger)

	// Trip the circuit breaker manually
	circuit.Trip("test_trip")

	opp := testOpportunity("test-market-1", 100.0)

	// Execute should reject due to tripped circuit
	exec := manager.Execute(context.Background(), opp)

	if exec.Status != executionStatusRejected {
		t.Errorf("expected status %q, got %q", executionStatusRejected, exec.Status)
	}

	if !strings.Contains(exec.Error, "circuit breaker") {
		t.Errorf("expected error to mention circuit breaker, got: %q", exec.Error)
	}

	if exec.OpportunityID != opp.ID {
		t.Errorf("expected opportunity ID %q, got %q", opp.ID, exec.OpportunityID)
	}

	if exec.ID == "" {
		t.Error("expected execution ID to be generated")
	}
}

func TestExecutionManager_RejectsWhenExceedsLimits(t *testing.T) {
	execCfg, riskCfg, cbCfg := testConfig()
	auditLogger, cleanup := setupTestAuditLogger(t)
	defer cleanup()

	circuit := risk.NewCircuitBreaker(riskCfg, cbCfg, auditLogger)
	positions := risk.NewPositionTracker(riskCfg)
	manager := NewManager(execCfg, circuit, positions, auditLogger)

	// Create opportunity that exceeds per-market limit (1000)
	opp := testOpportunity("test-market-2", 1500.0)

	// Execute should reject due to position limits
	exec := manager.Execute(context.Background(), opp)

	if exec.Status != executionStatusRejected {
		t.Errorf("expected status %q, got %q", executionStatusRejected, exec.Status)
	}

	if !strings.Contains(exec.Error, "position limit") {
		t.Errorf("expected error to mention position limit, got: %q", exec.Error)
	}
}

func TestExecutionManager_AcceptsValidOpportunity(t *testing.T) {
	execCfg, riskCfg, cbCfg := testConfig()
	auditLogger, cleanup := setupTestAuditLogger(t)
	defer cleanup()

	circuit := risk.NewCircuitBreaker(riskCfg, cbCfg, auditLogger)
	positions := risk.NewPositionTracker(riskCfg)
	manager := NewManager(execCfg, circuit, positions, auditLogger)

	// Create valid opportunity within limits
	opp := testOpportunity("test-market-3", 500.0)

	// Execute should accept (pending status since execution not implemented)
	exec := manager.Execute(context.Background(), opp)

	if exec.Status != executionStatusPending {
		t.Errorf("expected status %q, got %q", executionStatusPending, exec.Status)
	}

	if exec.Error != "" {
		t.Errorf("expected no error, got: %q", exec.Error)
	}

	if exec.OpportunityID != opp.ID {
		t.Errorf("expected opportunity ID %q, got %q", opp.ID, exec.OpportunityID)
	}

	if exec.ID == "" {
		t.Error("expected execution ID to be generated")
	}

	if exec.Timestamp.IsZero() {
		t.Error("expected timestamp to be set")
	}
}

func TestExecutionManager_TableDriven(t *testing.T) {
	tests := []struct {
		name           string
		tripCircuit    bool
		tripReason     string
		existingPos    float64
		oppSize        float64
		expectedStatus string
		errorContains  string
	}{
		{
			name:           "healthy circuit and within limits",
			tripCircuit:    false,
			existingPos:    0,
			oppSize:        100.0,
			expectedStatus: executionStatusPending,
			errorContains:  "",
		},
		{
			name:           "healthy circuit at market limit",
			tripCircuit:    false,
			existingPos:    500.0,
			oppSize:        500.0, // Total would be 1000, exactly at limit
			expectedStatus: executionStatusPending,
			errorContains:  "",
		},
		{
			name:           "circuit tripped by latency",
			tripCircuit:    true,
			tripReason:     risk.ReasonLatencySpike,
			existingPos:    0,
			oppSize:        100.0,
			expectedStatus: executionStatusRejected,
			errorContains:  "circuit breaker",
		},
		{
			name:           "circuit tripped by failures",
			tripCircuit:    true,
			tripReason:     risk.ReasonConsecutiveFailure,
			existingPos:    0,
			oppSize:        100.0,
			expectedStatus: executionStatusRejected,
			errorContains:  "circuit breaker",
		},
		{
			name:           "exceeds per-market limit",
			tripCircuit:    false,
			existingPos:    0,
			oppSize:        1001.0,
			expectedStatus: executionStatusRejected,
			errorContains:  "position limit",
		},
		{
			name:           "exceeds with existing position",
			tripCircuit:    false,
			existingPos:    600.0,
			oppSize:        500.0, // Total would be 1100, over 1000 limit
			expectedStatus: executionStatusRejected,
			errorContains:  "position limit",
		},
		{
			name:           "small trade with large existing position",
			tripCircuit:    false,
			existingPos:    999.0,
			oppSize:        1.0, // Exactly at limit
			expectedStatus: executionStatusPending,
			errorContains:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			execCfg, riskCfg, cbCfg := testConfig()
			auditLogger, cleanup := setupTestAuditLogger(t)
			defer cleanup()

			circuit := risk.NewCircuitBreaker(riskCfg, cbCfg, auditLogger)
			positions := risk.NewPositionTracker(riskCfg)
			manager := NewManager(execCfg, circuit, positions, auditLogger)

			// Setup test state
			if tt.tripCircuit {
				reason := tt.tripReason
				if reason == "" {
					reason = risk.ReasonManual
				}
				circuit.Trip(reason)
			}

			marketID := "table-test-market"
			if tt.existingPos > 0 {
				positions.RecordPosition(marketID, tt.existingPos)
			}

			opp := testOpportunity(marketID, tt.oppSize)

			// Execute
			exec := manager.Execute(context.Background(), opp)

			// Verify status
			if exec.Status != tt.expectedStatus {
				t.Errorf("expected status %q, got %q", tt.expectedStatus, exec.Status)
			}

			// Verify error message
			if tt.errorContains != "" {
				if !strings.Contains(exec.Error, tt.errorContains) {
					t.Errorf("expected error to contain %q, got: %q", tt.errorContains, exec.Error)
				}
			} else {
				if exec.Error != "" {
					t.Errorf("expected no error, got: %q", exec.Error)
				}
			}
		})
	}
}

func TestExecutionManager_NilAuditLogger(t *testing.T) {
	execCfg, riskCfg, cbCfg := testConfig()

	// Create circuit breaker with nil audit logger
	circuit := risk.NewCircuitBreaker(riskCfg, cbCfg, nil)
	positions := risk.NewPositionTracker(riskCfg)

	// Manager with nil audit logger should not panic
	manager := NewManager(execCfg, circuit, positions, nil)

	opp := testOpportunity("nil-audit-test", 100.0)

	// Should not panic
	exec := manager.Execute(context.Background(), opp)

	if exec.Status != executionStatusPending {
		t.Errorf("expected status %q, got %q", executionStatusPending, exec.Status)
	}
}

func TestExecutionManager_OpportunityWithoutPair(t *testing.T) {
	execCfg, riskCfg, cbCfg := testConfig()
	auditLogger, cleanup := setupTestAuditLogger(t)
	defer cleanup()

	circuit := risk.NewCircuitBreaker(riskCfg, cbCfg, auditLogger)
	positions := risk.NewPositionTracker(riskCfg)
	manager := NewManager(execCfg, circuit, positions, auditLogger)

	// Create opportunity without pair info
	opp := domain.Opportunity{
		ID:         "no-pair-opp",
		Type:       domain.OpportunityTypeDutchBook,
		Pair:       nil, // No pair
		BuyVenue:   domain.ExchangePolymarket,
		BuyPrice:   0.40,
		SellVenue:  domain.ExchangePolymarket,
		SellPrice:  0.65,
		Spread:     0.25,
		MaxSize:    100.0,
		DetectedAt: time.Now().UTC(),
	}

	// Should handle nil pair gracefully (uses opportunity ID as market ID)
	exec := manager.Execute(context.Background(), opp)

	if exec.Status != executionStatusPending {
		t.Errorf("expected status %q, got %q", executionStatusPending, exec.Status)
	}
}

func TestExecutionManager_ExecutionIDGeneration(t *testing.T) {
	execCfg, riskCfg, cbCfg := testConfig()
	auditLogger, cleanup := setupTestAuditLogger(t)
	defer cleanup()

	circuit := risk.NewCircuitBreaker(riskCfg, cbCfg, auditLogger)
	positions := risk.NewPositionTracker(riskCfg)
	manager := NewManager(execCfg, circuit, positions, auditLogger)

	opp := testOpportunity("id-test-market", 100.0)

	exec1 := manager.Execute(context.Background(), opp)
	exec2 := manager.Execute(context.Background(), opp)

	// Execution IDs should be unique (or at least have the exec- prefix)
	if !strings.HasPrefix(exec1.ID, "exec-") {
		t.Errorf("expected execution ID to have 'exec-' prefix, got: %q", exec1.ID)
	}

	if !strings.HasPrefix(exec2.ID, "exec-") {
		t.Errorf("expected execution ID to have 'exec-' prefix, got: %q", exec2.ID)
	}

	// Note: Due to timestamp resolution, IDs could be the same if executed very quickly
	// This is acceptable for current implementation but would need UUID for production
}

func TestExecutionManager_GlobalExposureLimit(t *testing.T) {
	execCfg, riskCfg, cbCfg := testConfig()
	auditLogger, cleanup := setupTestAuditLogger(t)
	defer cleanup()

	circuit := risk.NewCircuitBreaker(riskCfg, cbCfg, auditLogger)
	positions := risk.NewPositionTracker(riskCfg)
	manager := NewManager(execCfg, circuit, positions, auditLogger)

	// Fill up positions across multiple markets to approach global limit (10000)
	for i := 0; i < 9; i++ {
		marketID := strings.Repeat("m", i+1) // Different market IDs
		positions.RecordPosition(marketID, 1000.0)
	}
	// Now at 9000 global exposure

	// Try to add 1500 more - would exceed global limit of 10000
	opp := testOpportunity("new-market", 1500.0)
	exec := manager.Execute(context.Background(), opp)

	if exec.Status != executionStatusRejected {
		t.Errorf("expected status %q, got %q", executionStatusRejected, exec.Status)
	}

	if !strings.Contains(exec.Error, "position limit") {
		t.Errorf("expected error to mention position limit, got: %q", exec.Error)
	}
}
