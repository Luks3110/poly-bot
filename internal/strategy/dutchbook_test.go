package strategy

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/frn-lucas/poly-bot/internal/domain"
)

const floatTolerance = 1e-9

// floatEquals compares two floats with tolerance for floating-point precision.
func floatEquals(a, b float64) bool {
	return math.Abs(a-b) < floatTolerance
}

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

func TestDutchBookScanner_Name(t *testing.T) {
	scanner := NewDutchBookScanner(3.5, nil, 50*time.Millisecond)
	if scanner.Name() != "dutch_book_scanner" {
		t.Errorf("expected name 'dutch_book_scanner', got '%s'", scanner.Name())
	}
}

func TestDutchBookScanner_DetectsOpportunity(t *testing.T) {
	// YES ask 0.45 + NO ask 0.50 = 0.95 < 1.0
	// Profit = 1.0 - 0.95 = 0.05 (5%)
	// Spread % = 0.05 / 0.95 * 100 = 5.26% > 3.5% threshold
	pairs := []domain.MarketPair{
		testMarketPair("event-1", "Test Event"),
	}
	scanner := NewDutchBookScanner(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	// Start scanner in background
	go scanner.Run(ctx, tickChan, oppChan)

	// Send YES tick
	tickChan <- testTick("event-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)

	// Send NO tick - should trigger opportunity detection
	tickChan <- testTick("event-1", domain.OutcomeNo, domain.ExchangePolymarket, 0.45, 0.50, 100, 100)

	// Wait for opportunity
	select {
	case opp := <-oppChan:
		if opp.Type != domain.OpportunityTypeDutchBook {
			t.Errorf("expected opportunity type %s, got %s", domain.OpportunityTypeDutchBook, opp.Type)
		}
		if opp.BuyVenue != domain.ExchangePolymarket {
			t.Errorf("expected buy venue %s, got %s", domain.ExchangePolymarket, opp.BuyVenue)
		}
		if opp.BuyPrice != 0.45 { // YES ask price
			t.Errorf("expected buy price 0.45, got %f", opp.BuyPrice)
		}
		if opp.SellPrice != 0.50 { // NO ask price
			t.Errorf("expected sell price 0.50, got %f", opp.SellPrice)
		}
		expectedSpread := 0.05 // 1.0 - (0.45 + 0.50)
		if !floatEquals(opp.Spread, expectedSpread) {
			t.Errorf("expected spread %f, got %f", expectedSpread, opp.Spread)
		}
		if opp.MaxSize != 100 {
			t.Errorf("expected max size 100, got %f", opp.MaxSize)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected opportunity to be detected, but none received")
	}
}

func TestDutchBookScanner_NoOpportunityWhenSpreadTooSmall(t *testing.T) {
	// YES ask 0.48 + NO ask 0.50 = 0.98 < 1.0
	// Profit = 1.0 - 0.98 = 0.02 (2%)
	// Spread % = 0.02 / 0.98 * 100 = 2.04% < 3.5% threshold
	pairs := []domain.MarketPair{
		testMarketPair("event-1", "Test Event"),
	}
	scanner := NewDutchBookScanner(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	// Start scanner in background
	go scanner.Run(ctx, tickChan, oppChan)

	// Send YES tick
	tickChan <- testTick("event-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.43, 0.48, 100, 100)

	// Send NO tick - spread too small for opportunity
	tickChan <- testTick("event-1", domain.OutcomeNo, domain.ExchangePolymarket, 0.45, 0.50, 100, 100)

	// Should not receive any opportunity
	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity, but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: no opportunity detected
	}
}

func TestDutchBookScanner_NoOpportunityWhenTotalCostAboveOne(t *testing.T) {
	// YES ask 0.55 + NO ask 0.50 = 1.05 > 1.0 (no profit)
	pairs := []domain.MarketPair{
		testMarketPair("event-1", "Test Event"),
	}
	scanner := NewDutchBookScanner(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go scanner.Run(ctx, tickChan, oppChan)

	tickChan <- testTick("event-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.50, 0.55, 100, 100)
	tickChan <- testTick("event-1", domain.OutcomeNo, domain.ExchangePolymarket, 0.45, 0.50, 100, 100)

	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity (cost > 1.0), but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: no opportunity detected
	}
}

func TestDutchBookScanner_IgnoresUnwatchedMarkets(t *testing.T) {
	// Only watching event-1, ticks for event-2 should be ignored
	pairs := []domain.MarketPair{
		testMarketPair("event-1", "Test Event"),
	}
	scanner := NewDutchBookScanner(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go scanner.Run(ctx, tickChan, oppChan)

	// Send ticks for unwatched market (would be profitable if watched)
	tickChan <- testTick("event-2", domain.OutcomeYes, domain.ExchangePolymarket, 0.35, 0.40, 100, 100)
	tickChan <- testTick("event-2", domain.OutcomeNo, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)

	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity for unwatched market, but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: no opportunity detected for unwatched market
	}
}

func TestDutchBookScanner_RequiresBothOutcomes(t *testing.T) {
	// Only YES tick, no NO tick yet - should not detect opportunity
	pairs := []domain.MarketPair{
		testMarketPair("event-1", "Test Event"),
	}
	scanner := NewDutchBookScanner(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go scanner.Run(ctx, tickChan, oppChan)

	// Only send YES tick
	tickChan <- testTick("event-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.35, 0.40, 100, 100)

	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity with only one outcome, but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: no opportunity detected without both outcomes
	}
}

func TestDutchBookScanner_MaxSizeLimitedBySmallestLiquidity(t *testing.T) {
	// YES has 50 size, NO has 100 size - max should be 50
	pairs := []domain.MarketPair{
		testMarketPair("event-1", "Test Event"),
	}
	scanner := NewDutchBookScanner(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go scanner.Run(ctx, tickChan, oppChan)

	tickChan <- testTick("event-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 50, 50) // 50 ask size
	tickChan <- testTick("event-1", domain.OutcomeNo, domain.ExchangePolymarket, 0.45, 0.50, 100, 100)

	select {
	case opp := <-oppChan:
		if opp.MaxSize != 50 {
			t.Errorf("expected max size 50 (limited by YES liquidity), got %f", opp.MaxSize)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected opportunity to be detected")
	}
}

func TestDutchBookScanner_ContextCancellation(t *testing.T) {
	pairs := []domain.MarketPair{
		testMarketPair("event-1", "Test Event"),
	}
	scanner := NewDutchBookScanner(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	done := make(chan struct{})
	go func() {
		scanner.Run(ctx, tickChan, oppChan)
		close(done)
	}()

	// Cancel context
	cancel()

	// Run should exit
	select {
	case <-done:
		// Success: Run exited after context cancellation
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Run did not exit after context cancellation")
	}
}

func TestDutchBookScanner_ChannelClosed(t *testing.T) {
	pairs := []domain.MarketPair{
		testMarketPair("event-1", "Test Event"),
	}
	scanner := NewDutchBookScanner(3.5, pairs, 50*time.Millisecond)

	ctx := context.Background()
	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	done := make(chan struct{})
	go func() {
		scanner.Run(ctx, tickChan, oppChan)
		close(done)
	}()

	// Close tick channel
	close(tickChan)

	// Run should exit
	select {
	case <-done:
		// Success: Run exited after channel closed
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Run did not exit after tick channel closed")
	}
}

func TestDutchBookScanner_InvalidTicksIgnored(t *testing.T) {
	pairs := []domain.MarketPair{
		testMarketPair("event-1", "Test Event"),
	}
	scanner := NewDutchBookScanner(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go scanner.Run(ctx, tickChan, oppChan)

	// Send invalid ticks (missing required fields)
	tickChan <- domain.MarketTick{} // Empty tick
	tickChan <- domain.MarketTick{EventID: "event-1"} // Missing outcome and exchange
	tickChan <- domain.MarketTick{EventID: "event-1", Outcome: domain.OutcomeYes} // Missing exchange

	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity from invalid ticks, but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: invalid ticks ignored
	}
}

func TestDutchBookScanner_MultipleExchangesSeparateTracking(t *testing.T) {
	// Dutch book on each exchange should be tracked separately
	pairs := []domain.MarketPair{
		testMarketPair("event-1", "Test Event"),
	}
	scanner := NewDutchBookScanner(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go scanner.Run(ctx, tickChan, oppChan)

	// Send YES on Polymarket
	tickChan <- testTick("event-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)

	// Send NO on Kalshi (different exchange) - should NOT trigger opportunity
	tickChan <- testTick("event-1", domain.OutcomeNo, domain.ExchangeKalshi, 0.45, 0.50, 100, 100)

	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity (different exchanges), but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: no opportunity because ticks from different exchanges
	}

	// Now send NO on Polymarket - should trigger opportunity
	tickChan <- testTick("event-1", domain.OutcomeNo, domain.ExchangePolymarket, 0.45, 0.50, 100, 100)

	select {
	case opp := <-oppChan:
		if opp.BuyVenue != domain.ExchangePolymarket {
			t.Errorf("expected buy venue Polymarket, got %s", opp.BuyVenue)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected opportunity on same exchange")
	}
}

func TestDutchBookScanner_ZeroAskSizeIgnored(t *testing.T) {
	// Even if prices look good, zero size means no opportunity
	pairs := []domain.MarketPair{
		testMarketPair("event-1", "Test Event"),
	}
	scanner := NewDutchBookScanner(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go scanner.Run(ctx, tickChan, oppChan)

	tickChan <- testTick("event-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 0) // Zero ask size
	tickChan <- testTick("event-1", domain.OutcomeNo, domain.ExchangePolymarket, 0.45, 0.50, 100, 100)

	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity with zero size, but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: no opportunity when size is zero
	}
}

func TestDutchBookScanner_TableDriven(t *testing.T) {
	tests := []struct {
		name           string
		minSpreadPct   float64
		yesAsk         float64
		noAsk          float64
		yesSize        float64
		noSize         float64
		expectOpp      bool
		expectedSpread float64
		expectedSize   float64
	}{
		{
			name:           "profitable dutch book 5% spread",
			minSpreadPct:   3.5,
			yesAsk:         0.45,
			noAsk:          0.50,
			yesSize:        100,
			noSize:         100,
			expectOpp:      true,
			expectedSpread: 0.05,
			expectedSize:   100,
		},
		{
			name:           "profitable dutch book 10% spread",
			minSpreadPct:   3.5,
			yesAsk:         0.40,
			noAsk:          0.50,
			yesSize:        100,
			noSize:         100,
			expectOpp:      true,
			expectedSpread: 0.10,
			expectedSize:   100,
		},
		{
			name:         "spread below threshold",
			minSpreadPct: 3.5,
			yesAsk:       0.48,
			noAsk:        0.50,
			yesSize:      100,
			noSize:       100,
			expectOpp:    false,
		},
		{
			name:         "no profit - cost equals 1.0",
			minSpreadPct: 3.5,
			yesAsk:       0.50,
			noAsk:        0.50,
			yesSize:      100,
			noSize:       100,
			expectOpp:    false,
		},
		{
			name:         "no profit - cost exceeds 1.0",
			minSpreadPct: 3.5,
			yesAsk:       0.55,
			noAsk:        0.50,
			yesSize:      100,
			noSize:       100,
			expectOpp:    false,
		},
		{
			name:           "size limited by YES",
			minSpreadPct:   3.5,
			yesAsk:         0.45,
			noAsk:          0.50,
			yesSize:        25,
			noSize:         100,
			expectOpp:      true,
			expectedSpread: 0.05,
			expectedSize:   25,
		},
		{
			name:           "size limited by NO",
			minSpreadPct:   3.5,
			yesAsk:         0.45,
			noAsk:          0.50,
			yesSize:        100,
			noSize:         30,
			expectOpp:      true,
			expectedSpread: 0.05,
			expectedSize:   30,
		},
		{
			name:           "higher threshold met",
			minSpreadPct:   5.0,
			yesAsk:         0.45,
			noAsk:          0.50,
			yesSize:        100,
			noSize:         100,
			expectOpp:      true, // 5.26% > 5.0%
			expectedSpread: 0.05,
			expectedSize:   100,
		},
		{
			name:         "higher threshold not met",
			minSpreadPct: 6.0,
			yesAsk:       0.45,
			noAsk:        0.50,
			yesSize:      100,
			noSize:       100,
			expectOpp:    false, // 5.26% < 6.0%
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pairs := []domain.MarketPair{
				testMarketPair("event-1", "Test Event"),
			}
			scanner := NewDutchBookScanner(tt.minSpreadPct, pairs, 50*time.Millisecond)

			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			defer cancel()

			tickChan := make(chan domain.MarketTick, 10)
			oppChan := make(chan domain.Opportunity, 10)

			go scanner.Run(ctx, tickChan, oppChan)

			tickChan <- testTick("event-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.0, tt.yesAsk, 0, tt.yesSize)
			tickChan <- testTick("event-1", domain.OutcomeNo, domain.ExchangePolymarket, 0.0, tt.noAsk, 0, tt.noSize)

			if tt.expectOpp {
				select {
				case opp := <-oppChan:
					if !floatEquals(opp.Spread, tt.expectedSpread) {
						t.Errorf("expected spread %f, got %f", tt.expectedSpread, opp.Spread)
					}
					if !floatEquals(opp.MaxSize, tt.expectedSize) {
						t.Errorf("expected size %f, got %f", tt.expectedSize, opp.MaxSize)
					}
				case <-time.After(500 * time.Millisecond):
					t.Fatal("expected opportunity but none received")
				}
			} else {
				select {
				case opp := <-oppChan:
					t.Fatalf("expected no opportunity, but received: %+v", opp)
				case <-time.After(200 * time.Millisecond):
					// Expected: no opportunity
				}
			}
		})
	}
}
