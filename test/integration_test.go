// Package test provides integration tests for the arbitrage engine.
// These tests verify the complete pipeline from tick processing through
// opportunity detection to execution management.
package test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/frn-lucas/poly-bot/internal/config"
	"github.com/frn-lucas/poly-bot/internal/domain"
	"github.com/frn-lucas/poly-bot/internal/execution"
	"github.com/frn-lucas/poly-bot/internal/risk"
	"github.com/frn-lucas/poly-bot/internal/strategy"
)

// testMarketPair creates a MarketPair for testing.
func testMarketPair(id, label string) domain.MarketPair {
	return domain.MarketPair{
		PolymarketID: id,
		KalshiTicker: "kalshi-" + id,
		Label:        label,
	}
}

// testTick creates a MarketTick for testing.
func testTick(eventID, outcome, exchange string, bidPrice, askPrice, bidSize, askSize float64) domain.MarketTick {
	return domain.MarketTick{
		EventID:   eventID,
		Outcome:   outcome,
		Exchange:  exchange,
		BidPrice:  bidPrice,
		AskPrice:  askPrice,
		BidSize:   bidSize,
		AskSize:   askSize,
		Timestamp: time.Now(),
	}
}

// testConfigs returns test configurations.
func testConfigs() (config.RiskConfig, config.CircuitBreakerConfig, *config.ExecutionConfig) {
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

	execCfg := &config.ExecutionConfig{
		PolyConfirmTimeout:   30 * time.Second,
		KalshiConfirmTimeout: 5 * time.Second,
	}

	return riskCfg, cbCfg, execCfg
}

// TestEndToEnd_DutchBookDetectionAndExecution tests the full pipeline from
// tick processing through opportunity detection to execution.
func TestEndToEnd_DutchBookDetectionAndExecution(t *testing.T) {
	// Setup: Create market pair in watchlist
	pairs := []domain.MarketPair{
		testMarketPair("btc-election-2024", "BTC Election 2024"),
	}

	// Create components
	riskCfg, cbCfg, execCfg := testConfigs()
	circuit := risk.NewCircuitBreaker(riskCfg, cbCfg, nil)
	positions := risk.NewPositionTracker(riskCfg)
	execManager := execution.NewManager(execCfg, circuit, positions, nil)
	dutchBook := strategy.NewDutchBookScanner(3.5, pairs)

	// Create channels
	tickChan := make(chan domain.MarketTick, 100)
	oppChan := make(chan domain.Opportunity, 10)

	// Create context with timeout to prevent hanging
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Start DutchBookScanner in goroutine
	scannerDone := make(chan struct{})
	go func() {
		dutchBook.Run(ctx, tickChan, oppChan)
		close(scannerDone)
	}()

	// Send ticks that create a dutch book opportunity
	// YES ask 0.45 + NO ask 0.50 = 0.95 < 1.0
	// Profit = 1.0 - 0.95 = 0.05 (5%)
	// Spread % = 0.05 / 0.95 * 100 = 5.26% > 3.5% threshold
	tickChan <- testTick("btc-election-2024", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)
	tickChan <- testTick("btc-election-2024", domain.OutcomeNo, domain.ExchangePolymarket, 0.45, 0.50, 100, 100)

	// Wait for opportunity
	var opp domain.Opportunity
	select {
	case opp = <-oppChan:
		// Verify opportunity details
		if opp.Type != domain.OpportunityTypeDutchBook {
			t.Errorf("expected opportunity type %s, got %s", domain.OpportunityTypeDutchBook, opp.Type)
		}
		if opp.BuyVenue != domain.ExchangePolymarket {
			t.Errorf("expected buy venue %s, got %s", domain.ExchangePolymarket, opp.BuyVenue)
		}
		if opp.BuyPrice != 0.45 {
			t.Errorf("expected buy price 0.45, got %f", opp.BuyPrice)
		}
		if opp.SellPrice != 0.50 {
			t.Errorf("expected sell price 0.50, got %f", opp.SellPrice)
		}
		expectedSpread := 0.05
		if opp.Spread < expectedSpread-0.001 || opp.Spread > expectedSpread+0.001 {
			t.Errorf("expected spread ~%f, got %f", expectedSpread, opp.Spread)
		}
		if opp.MaxSize != 100 {
			t.Errorf("expected max size 100, got %f", opp.MaxSize)
		}
		t.Logf("Opportunity detected: %+v", opp)
	case <-time.After(2 * time.Second):
		t.Fatal("expected opportunity to be detected, but none received")
	}

	// Pass opportunity to execution manager
	exec := execManager.Execute(ctx, opp)

	// Verify execution status is "pending" (not rejected)
	if exec.Status != "pending" {
		t.Errorf("expected execution status 'pending', got '%s'", exec.Status)
	}
	if exec.Error != "" {
		t.Errorf("expected no error, got: %s", exec.Error)
	}
	if exec.OpportunityID != opp.ID {
		t.Errorf("expected opportunity ID %s, got %s", opp.ID, exec.OpportunityID)
	}
	if exec.ID == "" {
		t.Error("expected execution ID to be generated")
	}
	t.Logf("Execution result: %+v", exec)

	// Cleanup
	cancel()
	<-scannerDone
}

// TestEndToEnd_CircuitBreakerPreventsExecution tests that a tripped circuit
// breaker prevents execution even when opportunities are detected.
func TestEndToEnd_CircuitBreakerPreventsExecution(t *testing.T) {
	// Setup: Create market pair in watchlist
	pairs := []domain.MarketPair{
		testMarketPair("eth-price-2024", "ETH Price 2024"),
	}

	// Create components
	riskCfg, cbCfg, execCfg := testConfigs()
	circuit := risk.NewCircuitBreaker(riskCfg, cbCfg, nil)
	positions := risk.NewPositionTracker(riskCfg)
	execManager := execution.NewManager(execCfg, circuit, positions, nil)
	dutchBook := strategy.NewDutchBookScanner(3.5, pairs)

	// Trip circuit breaker BEFORE executing
	circuit.Trip(risk.ReasonManual)

	// Verify circuit is tripped
	if circuit.IsHealthy() {
		t.Fatal("expected circuit to be tripped")
	}

	// Create channels
	tickChan := make(chan domain.MarketTick, 100)
	oppChan := make(chan domain.Opportunity, 10)

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Start DutchBookScanner in goroutine
	scannerDone := make(chan struct{})
	go func() {
		dutchBook.Run(ctx, tickChan, oppChan)
		close(scannerDone)
	}()

	// Send ticks that create a dutch book opportunity
	tickChan <- testTick("eth-price-2024", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)
	tickChan <- testTick("eth-price-2024", domain.OutcomeNo, domain.ExchangePolymarket, 0.45, 0.50, 100, 100)

	// Wait for opportunity
	var opp domain.Opportunity
	select {
	case opp = <-oppChan:
		t.Logf("Opportunity detected despite tripped circuit: %+v", opp)
	case <-time.After(2 * time.Second):
		t.Fatal("expected opportunity to be detected, but none received")
	}

	// Try to execute - should be rejected due to tripped circuit
	exec := execManager.Execute(ctx, opp)

	// Verify execution is rejected
	if exec.Status != "rejected" {
		t.Errorf("expected execution status 'rejected', got '%s'", exec.Status)
	}
	if !strings.Contains(exec.Error, "circuit breaker") {
		t.Errorf("expected error to mention 'circuit breaker', got: %s", exec.Error)
	}
	t.Logf("Execution correctly rejected: %+v", exec)

	// Cleanup
	cancel()
	<-scannerDone
}

// TestEndToEnd_PositionLimitPreventsExecution tests that position limits
// prevent execution when the trade would exceed limits.
func TestEndToEnd_PositionLimitPreventsExecution(t *testing.T) {
	// Setup: Create market pair in watchlist
	pairs := []domain.MarketPair{
		testMarketPair("sol-price-2024", "SOL Price 2024"),
	}

	// Create components with low position limit
	riskCfg := config.RiskConfig{
		MaxPositionPerMarket: 50.0, // Very low limit
		MaxGlobalExposure:    100.0,
		MinSpreadPct:         3.5,
		SessionLossLimit:     500.0,
	}
	cbCfg := config.CircuitBreakerConfig{
		MaxLatencyMs:           200,
		MaxConsecutiveFailures: 3,
	}
	execCfg := &config.ExecutionConfig{
		PolyConfirmTimeout:   30 * time.Second,
		KalshiConfirmTimeout: 5 * time.Second,
	}

	circuit := risk.NewCircuitBreaker(riskCfg, cbCfg, nil)
	positions := risk.NewPositionTracker(riskCfg)
	execManager := execution.NewManager(execCfg, circuit, positions, nil)
	dutchBook := strategy.NewDutchBookScanner(3.5, pairs)

	// Verify circuit is healthy
	if !circuit.IsHealthy() {
		t.Fatal("expected circuit to be healthy")
	}

	// Create channels
	tickChan := make(chan domain.MarketTick, 100)
	oppChan := make(chan domain.Opportunity, 10)

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Start DutchBookScanner in goroutine
	scannerDone := make(chan struct{})
	go func() {
		dutchBook.Run(ctx, tickChan, oppChan)
		close(scannerDone)
	}()

	// Send ticks that create a dutch book opportunity with size > position limit
	// Size is 100 but limit is 50
	tickChan <- testTick("sol-price-2024", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)
	tickChan <- testTick("sol-price-2024", domain.OutcomeNo, domain.ExchangePolymarket, 0.45, 0.50, 100, 100)

	// Wait for opportunity
	var opp domain.Opportunity
	select {
	case opp = <-oppChan:
		if opp.MaxSize != 100 {
			t.Errorf("expected opportunity size 100, got %f", opp.MaxSize)
		}
		t.Logf("Opportunity detected with size %f: %+v", opp.MaxSize, opp)
	case <-time.After(2 * time.Second):
		t.Fatal("expected opportunity to be detected, but none received")
	}

	// Try to execute - should be rejected due to position limit
	exec := execManager.Execute(ctx, opp)

	// Verify execution is rejected
	if exec.Status != "rejected" {
		t.Errorf("expected execution status 'rejected', got '%s'", exec.Status)
	}
	if !strings.Contains(exec.Error, "position limit") {
		t.Errorf("expected error to mention 'position limit', got: %s", exec.Error)
	}
	t.Logf("Execution correctly rejected due to position limit: %+v", exec)

	// Cleanup
	cancel()
	<-scannerDone
}

// TestEndToEnd_MultipleOpportunities tests processing multiple opportunities
// through the pipeline.
func TestEndToEnd_MultipleOpportunities(t *testing.T) {
	// Setup: Create multiple market pairs
	pairs := []domain.MarketPair{
		testMarketPair("market-a", "Market A"),
		testMarketPair("market-b", "Market B"),
	}

	// Create components
	riskCfg, cbCfg, execCfg := testConfigs()
	circuit := risk.NewCircuitBreaker(riskCfg, cbCfg, nil)
	positions := risk.NewPositionTracker(riskCfg)
	execManager := execution.NewManager(execCfg, circuit, positions, nil)
	dutchBook := strategy.NewDutchBookScanner(3.5, pairs)

	// Create channels
	tickChan := make(chan domain.MarketTick, 100)
	oppChan := make(chan domain.Opportunity, 10)

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Start DutchBookScanner
	scannerDone := make(chan struct{})
	go func() {
		dutchBook.Run(ctx, tickChan, oppChan)
		close(scannerDone)
	}()

	// Send ticks for market-a
	tickChan <- testTick("market-a", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 50, 50)
	tickChan <- testTick("market-a", domain.OutcomeNo, domain.ExchangePolymarket, 0.45, 0.50, 50, 50)

	// Wait for first opportunity
	var opp1 domain.Opportunity
	select {
	case opp1 = <-oppChan:
		t.Logf("First opportunity detected: %+v", opp1)
	case <-time.After(2 * time.Second):
		t.Fatal("expected first opportunity")
	}

	// Send ticks for market-b
	tickChan <- testTick("market-b", domain.OutcomeYes, domain.ExchangePolymarket, 0.35, 0.40, 75, 75)
	tickChan <- testTick("market-b", domain.OutcomeNo, domain.ExchangePolymarket, 0.40, 0.45, 75, 75)

	// Wait for second opportunity
	var opp2 domain.Opportunity
	select {
	case opp2 = <-oppChan:
		t.Logf("Second opportunity detected: %+v", opp2)
	case <-time.After(2 * time.Second):
		t.Fatal("expected second opportunity")
	}

	// Execute both opportunities
	exec1 := execManager.Execute(ctx, opp1)
	exec2 := execManager.Execute(ctx, opp2)

	// Both should be pending (accepted)
	if exec1.Status != "pending" {
		t.Errorf("expected first execution status 'pending', got '%s'", exec1.Status)
	}
	if exec2.Status != "pending" {
		t.Errorf("expected second execution status 'pending', got '%s'", exec2.Status)
	}

	t.Logf("Both executions accepted: exec1=%s, exec2=%s", exec1.Status, exec2.Status)

	// Cleanup
	cancel()
	<-scannerDone
}

// TestEndToEnd_NoOpportunityWhenSpreadTooLow tests that opportunities below
// the spread threshold are not detected.
func TestEndToEnd_NoOpportunityWhenSpreadTooLow(t *testing.T) {
	// Setup
	pairs := []domain.MarketPair{
		testMarketPair("low-spread-market", "Low Spread Market"),
	}

	dutchBook := strategy.NewDutchBookScanner(3.5, pairs)

	// Create channels
	tickChan := make(chan domain.MarketTick, 100)
	oppChan := make(chan domain.Opportunity, 10)

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Start DutchBookScanner
	scannerDone := make(chan struct{})
	go func() {
		dutchBook.Run(ctx, tickChan, oppChan)
		close(scannerDone)
	}()

	// Send ticks with spread below threshold
	// YES ask 0.48 + NO ask 0.50 = 0.98 < 1.0
	// Profit = 1.0 - 0.98 = 0.02 (2%)
	// Spread % = 0.02 / 0.98 * 100 = 2.04% < 3.5% threshold
	tickChan <- testTick("low-spread-market", domain.OutcomeYes, domain.ExchangePolymarket, 0.43, 0.48, 100, 100)
	tickChan <- testTick("low-spread-market", domain.OutcomeNo, domain.ExchangePolymarket, 0.45, 0.50, 100, 100)

	// Should NOT receive any opportunity
	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity with low spread, but received: %+v", opp)
	case <-time.After(500 * time.Millisecond):
		t.Log("Correctly did not detect opportunity with spread below threshold")
	}

	// Cleanup
	cancel()
	<-scannerDone
}

// TestEndToEnd_TableDriven provides a comprehensive table-driven test for
// various scenarios through the pipeline.
func TestEndToEnd_TableDriven(t *testing.T) {
	tests := []struct {
		name               string
		yesAsk             float64
		noAsk              float64
		yesSize            float64
		noSize             float64
		maxPosPerMarket    float64
		tripCircuit        bool
		expectOpportunity  bool
		expectExecAccepted bool
		errorContains      string
	}{
		{
			name:               "valid opportunity within limits",
			yesAsk:             0.45,
			noAsk:              0.50,
			yesSize:            100,
			noSize:             100,
			maxPosPerMarket:    1000,
			tripCircuit:        false,
			expectOpportunity:  true,
			expectExecAccepted: true,
		},
		{
			name:               "valid opportunity but circuit tripped",
			yesAsk:             0.45,
			noAsk:              0.50,
			yesSize:            100,
			noSize:             100,
			maxPosPerMarket:    1000,
			tripCircuit:        true,
			expectOpportunity:  true,
			expectExecAccepted: false,
			errorContains:      "circuit breaker",
		},
		{
			name:               "valid opportunity but exceeds position limit",
			yesAsk:             0.45,
			noAsk:              0.50,
			yesSize:            200,
			noSize:             200,
			maxPosPerMarket:    50,
			tripCircuit:        false,
			expectOpportunity:  true,
			expectExecAccepted: false,
			errorContains:      "position limit",
		},
		{
			name:              "no opportunity - spread too low",
			yesAsk:            0.48,
			noAsk:             0.50,
			yesSize:           100,
			noSize:            100,
			maxPosPerMarket:   1000,
			tripCircuit:       false,
			expectOpportunity: false,
		},
		{
			name:              "no opportunity - cost exceeds 1.0",
			yesAsk:            0.55,
			noAsk:             0.50,
			yesSize:           100,
			noSize:            100,
			maxPosPerMarket:   1000,
			tripCircuit:       false,
			expectOpportunity: false,
		},
		{
			name:               "opportunity with minimal size",
			yesAsk:             0.45,
			noAsk:              0.50,
			yesSize:            10,
			noSize:             100,
			maxPosPerMarket:    1000,
			tripCircuit:        false,
			expectOpportunity:  true,
			expectExecAccepted: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create unique market ID for this test
			marketID := "table-test-" + strings.ReplaceAll(tt.name, " ", "-")
			pairs := []domain.MarketPair{
				testMarketPair(marketID, tt.name),
			}

			// Create components with test-specific config
			riskCfg := config.RiskConfig{
				MaxPositionPerMarket: tt.maxPosPerMarket,
				MaxGlobalExposure:    10000,
				MinSpreadPct:         3.5,
				SessionLossLimit:     500,
			}
			cbCfg := config.CircuitBreakerConfig{
				MaxLatencyMs:           200,
				MaxConsecutiveFailures: 3,
			}
			execCfg := &config.ExecutionConfig{
				PolyConfirmTimeout:   30 * time.Second,
				KalshiConfirmTimeout: 5 * time.Second,
			}

			circuit := risk.NewCircuitBreaker(riskCfg, cbCfg, nil)
			positions := risk.NewPositionTracker(riskCfg)
			execManager := execution.NewManager(execCfg, circuit, positions, nil)
			dutchBook := strategy.NewDutchBookScanner(3.5, pairs)

			if tt.tripCircuit {
				circuit.Trip(risk.ReasonManual)
			}

			// Create channels
			tickChan := make(chan domain.MarketTick, 100)
			oppChan := make(chan domain.Opportunity, 10)

			// Create context with timeout
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()

			// Start scanner
			scannerDone := make(chan struct{})
			go func() {
				dutchBook.Run(ctx, tickChan, oppChan)
				close(scannerDone)
			}()

			// Send ticks
			tickChan <- testTick(marketID, domain.OutcomeYes, domain.ExchangePolymarket, 0, tt.yesAsk, 0, tt.yesSize)
			tickChan <- testTick(marketID, domain.OutcomeNo, domain.ExchangePolymarket, 0, tt.noAsk, 0, tt.noSize)

			if tt.expectOpportunity {
				// Wait for opportunity
				select {
				case opp := <-oppChan:
					// Execute opportunity
					exec := execManager.Execute(ctx, opp)

					if tt.expectExecAccepted {
						if exec.Status != "pending" {
							t.Errorf("expected execution status 'pending', got '%s' (error: %s)", exec.Status, exec.Error)
						}
					} else {
						if exec.Status != "rejected" {
							t.Errorf("expected execution status 'rejected', got '%s'", exec.Status)
						}
						if tt.errorContains != "" && !strings.Contains(exec.Error, tt.errorContains) {
							t.Errorf("expected error to contain '%s', got: %s", tt.errorContains, exec.Error)
						}
					}
				case <-time.After(1 * time.Second):
					t.Fatal("expected opportunity but none received")
				}
			} else {
				// Should not receive opportunity
				select {
				case opp := <-oppChan:
					t.Fatalf("expected no opportunity, but received: %+v", opp)
				case <-time.After(500 * time.Millisecond):
					// Expected: no opportunity
				}
			}

			// Cleanup
			cancel()
			<-scannerDone
		})
	}
}

// TestEndToEnd_ConcurrentExecution tests that the pipeline handles
// concurrent operations correctly.
func TestEndToEnd_ConcurrentExecution(t *testing.T) {
	// Setup
	pairs := []domain.MarketPair{
		testMarketPair("concurrent-market", "Concurrent Market"),
	}

	riskCfg, cbCfg, execCfg := testConfigs()
	circuit := risk.NewCircuitBreaker(riskCfg, cbCfg, nil)
	positions := risk.NewPositionTracker(riskCfg)
	execManager := execution.NewManager(execCfg, circuit, positions, nil)
	dutchBook := strategy.NewDutchBookScanner(3.5, pairs)

	// Create channels
	tickChan := make(chan domain.MarketTick, 100)
	oppChan := make(chan domain.Opportunity, 20)

	// Create context
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Start scanner
	scannerDone := make(chan struct{})
	go func() {
		dutchBook.Run(ctx, tickChan, oppChan)
		close(scannerDone)
	}()

	// Send initial ticks to establish state
	tickChan <- testTick("concurrent-market", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)
	tickChan <- testTick("concurrent-market", domain.OutcomeNo, domain.ExchangePolymarket, 0.45, 0.50, 100, 100)

	// Send more ticks to trigger more opportunities (price updates)
	for i := 0; i < 5; i++ {
		// Each update should still trigger opportunity detection since
		// the scanner rechecks on every tick
		tickChan <- testTick("concurrent-market", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)
		time.Sleep(10 * time.Millisecond)
	}

	// Wait a bit for processing
	time.Sleep(100 * time.Millisecond)

	// Cancel context to stop the scanner
	cancel()
	<-scannerDone

	// Close oppChan so we can drain it safely
	// Note: The scanner has already stopped, so no more writes will occur

	// Collect opportunities from the channel (now safe since scanner is stopped)
	var opportunities []domain.Opportunity
drainLoop:
	for {
		select {
		case opp, ok := <-oppChan:
			if !ok {
				break drainLoop
			}
			opportunities = append(opportunities, opp)
		default:
			break drainLoop
		}
	}

	// Execute all collected opportunities
	for _, opp := range opportunities {
		execCtx, execCancel := context.WithTimeout(context.Background(), 1*time.Second)
		exec := execManager.Execute(execCtx, opp)
		execCancel()
		if exec.Status != "pending" && exec.Status != "rejected" {
			t.Errorf("unexpected execution status: %s", exec.Status)
		}
	}

	t.Logf("Processed %d opportunities", len(opportunities))

	if len(opportunities) == 0 {
		t.Error("expected at least one opportunity to be detected")
	}
}
