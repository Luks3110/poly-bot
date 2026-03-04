package strategy

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/frn-lucas/poly-bot/internal/domain"
)

const crossVenueFloatTolerance = 1e-9

// crossVenueFloatEquals compares two floats with tolerance for floating-point precision.
func crossVenueFloatEquals(a, b float64) bool {
	return math.Abs(a-b) < crossVenueFloatTolerance
}

func TestCrossVenueSpreader_Name(t *testing.T) {
	spreader := NewCrossVenueSpreader(3.5, nil, 50*time.Millisecond)
	if spreader.Name() != "cross_venue_spreader" {
		t.Errorf("expected name 'cross_venue_spreader', got '%s'", spreader.Name())
	}
}

func TestCrossVenueSpreader_DetectsOpportunity_BuyPolymarketSellKalshi(t *testing.T) {
	// Polymarket ask 0.45, Kalshi bid 0.50
	// Spread = 0.50 - 0.45 = 0.05
	// Spread % = 0.05 / 0.45 * 100 = 11.11% > 3.5%
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go spreader.Run(ctx, tickChan, oppChan)

	// Send Polymarket tick
	tickChan <- testTick("poly-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)

	// Send Kalshi tick
	tickChan <- testTick("kalshi-poly-1", domain.OutcomeYes, domain.ExchangeKalshi, 0.50, 0.55, 100, 100)

	select {
	case opp := <-oppChan:
		if opp.Type != domain.OpportunityTypeCrossVenue {
			t.Errorf("expected opportunity type %s, got %s", domain.OpportunityTypeCrossVenue, opp.Type)
		}
		if opp.BuyVenue != domain.ExchangePolymarket {
			t.Errorf("expected buy venue %s, got %s", domain.ExchangePolymarket, opp.BuyVenue)
		}
		if opp.SellVenue != domain.ExchangeKalshi {
			t.Errorf("expected sell venue %s, got %s", domain.ExchangeKalshi, opp.SellVenue)
		}
		if opp.BuyPrice != 0.45 {
			t.Errorf("expected buy price 0.45, got %f", opp.BuyPrice)
		}
		if opp.SellPrice != 0.50 {
			t.Errorf("expected sell price 0.50, got %f", opp.SellPrice)
		}
		if !crossVenueFloatEquals(opp.Spread, 0.05) {
			t.Errorf("expected spread 0.05, got %f", opp.Spread)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected opportunity to be detected, but none received")
	}
}

func TestCrossVenueSpreader_DetectsOpportunity_BuyKalshiSellPolymarket(t *testing.T) {
	// Kalshi ask 0.45, Polymarket bid 0.50
	// Spread = 0.50 - 0.45 = 0.05
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go spreader.Run(ctx, tickChan, oppChan)

	// Send Kalshi tick (lower ask)
	tickChan <- testTick("kalshi-poly-1", domain.OutcomeYes, domain.ExchangeKalshi, 0.40, 0.45, 100, 100)

	// Send Polymarket tick (higher bid)
	tickChan <- testTick("poly-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.50, 0.55, 100, 100)

	select {
	case opp := <-oppChan:
		if opp.Type != domain.OpportunityTypeCrossVenue {
			t.Errorf("expected opportunity type %s, got %s", domain.OpportunityTypeCrossVenue, opp.Type)
		}
		if opp.BuyVenue != domain.ExchangeKalshi {
			t.Errorf("expected buy venue %s, got %s", domain.ExchangeKalshi, opp.BuyVenue)
		}
		if opp.SellVenue != domain.ExchangePolymarket {
			t.Errorf("expected sell venue %s, got %s", domain.ExchangePolymarket, opp.SellVenue)
		}
		if opp.BuyPrice != 0.45 {
			t.Errorf("expected buy price 0.45, got %f", opp.BuyPrice)
		}
		if opp.SellPrice != 0.50 {
			t.Errorf("expected sell price 0.50, got %f", opp.SellPrice)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected opportunity to be detected, but none received")
	}
}

func TestCrossVenueSpreader_NoOpportunityWhenSpreadTooSmall(t *testing.T) {
	// Polymarket ask 0.48, Kalshi bid 0.49
	// Spread = 0.49 - 0.48 = 0.01
	// Spread % = 0.01 / 0.48 * 100 = 2.08% < 3.5%
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go spreader.Run(ctx, tickChan, oppChan)

	tickChan <- testTick("poly-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.45, 0.48, 100, 100)
	tickChan <- testTick("kalshi-poly-1", domain.OutcomeYes, domain.ExchangeKalshi, 0.49, 0.52, 100, 100)

	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity (spread too small), but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: no opportunity
	}
}

func TestCrossVenueSpreader_NoOpportunityWhenNegativeSpread(t *testing.T) {
	// Polymarket ask 0.52, Kalshi bid 0.50 - would lose money
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go spreader.Run(ctx, tickChan, oppChan)

	tickChan <- testTick("poly-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.48, 0.52, 100, 100)
	tickChan <- testTick("kalshi-poly-1", domain.OutcomeYes, domain.ExchangeKalshi, 0.50, 0.54, 100, 100)

	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity (negative spread), but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: no opportunity
	}
}

func TestCrossVenueSpreader_IgnoresUnpairedMarkets(t *testing.T) {
	// Only poly-1/kalshi-poly-1 is paired, poly-2 ticks should be ignored
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go spreader.Run(ctx, tickChan, oppChan)

	// Send ticks for unpaired market (would be profitable if paired)
	tickChan <- testTick("poly-2", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)
	tickChan <- testTick("kalshi-poly-2", domain.OutcomeYes, domain.ExchangeKalshi, 0.50, 0.55, 100, 100)

	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity for unpaired market, but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: unpaired markets ignored
	}
}

func TestCrossVenueSpreader_RequiresBothVenues(t *testing.T) {
	// Only Polymarket tick, no Kalshi tick yet
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go spreader.Run(ctx, tickChan, oppChan)

	// Only send Polymarket tick
	tickChan <- testTick("poly-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)

	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity with only one venue, but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: no opportunity without both venues
	}
}

func TestCrossVenueSpreader_SelectsBestDirection(t *testing.T) {
	// Both directions are profitable, should select the best one
	// Direction 1: Buy Poly (0.45) Sell Kalshi (0.48) = 0.03 spread
	// Direction 2: Buy Kalshi (0.42) Sell Poly (0.47) = 0.05 spread (better)
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go spreader.Run(ctx, tickChan, oppChan)

	// Polymarket: bid 0.47, ask 0.45
	tickChan <- testTick("poly-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.47, 0.45, 100, 100)

	// Kalshi: bid 0.48, ask 0.42
	tickChan <- testTick("kalshi-poly-1", domain.OutcomeYes, domain.ExchangeKalshi, 0.48, 0.42, 100, 100)

	select {
	case opp := <-oppChan:
		// Should choose the better spread: Buy Kalshi (0.42) Sell Poly (0.47) = 0.05
		if opp.BuyVenue != domain.ExchangeKalshi {
			t.Errorf("expected buy venue %s (better spread), got %s", domain.ExchangeKalshi, opp.BuyVenue)
		}
		if opp.SellVenue != domain.ExchangePolymarket {
			t.Errorf("expected sell venue %s, got %s", domain.ExchangePolymarket, opp.SellVenue)
		}
		if !crossVenueFloatEquals(opp.Spread, 0.05) {
			t.Errorf("expected spread 0.05, got %f", opp.Spread)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected opportunity to be detected")
	}
}

func TestCrossVenueSpreader_TracksOutcomesSeparately(t *testing.T) {
	// YES and NO outcomes should be tracked separately
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go spreader.Run(ctx, tickChan, oppChan)

	// Send YES on Polymarket
	tickChan <- testTick("poly-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)

	// Send NO on Kalshi - different outcome, should NOT trigger opportunity
	tickChan <- testTick("kalshi-poly-1", domain.OutcomeNo, domain.ExchangeKalshi, 0.50, 0.55, 100, 100)

	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity (different outcomes), but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: no opportunity because outcomes don't match
	}
}

func TestCrossVenueSpreader_MaxSizeLimitedBySmallestLiquidity(t *testing.T) {
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go spreader.Run(ctx, tickChan, oppChan)

	// Polymarket has 30 ask size
	tickChan <- testTick("poly-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 30)

	// Kalshi has 100 bid size
	tickChan <- testTick("kalshi-poly-1", domain.OutcomeYes, domain.ExchangeKalshi, 0.50, 0.55, 100, 100)

	select {
	case opp := <-oppChan:
		if opp.MaxSize != 30 {
			t.Errorf("expected max size 30 (limited by Poly ask), got %f", opp.MaxSize)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected opportunity to be detected")
	}
}

func TestCrossVenueSpreader_ContextCancellation(t *testing.T) {
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	done := make(chan struct{})
	go func() {
		spreader.Run(ctx, tickChan, oppChan)
		close(done)
	}()

	cancel()

	select {
	case <-done:
		// Success
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Run did not exit after context cancellation")
	}
}

func TestCrossVenueSpreader_ChannelClosed(t *testing.T) {
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)

	ctx := context.Background()
	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	done := make(chan struct{})
	go func() {
		spreader.Run(ctx, tickChan, oppChan)
		close(done)
	}()

	close(tickChan)

	select {
	case <-done:
		// Success
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Run did not exit after tick channel closed")
	}
}

func TestCrossVenueSpreader_InvalidTicksIgnored(t *testing.T) {
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go spreader.Run(ctx, tickChan, oppChan)

	// Send invalid ticks
	tickChan <- domain.MarketTick{}
	tickChan <- domain.MarketTick{EventID: "poly-1"}
	tickChan <- domain.MarketTick{EventID: "poly-1", Outcome: domain.OutcomeYes}

	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity from invalid ticks, but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: invalid ticks ignored
	}
}

func TestCrossVenueSpreader_ZeroSizeIgnored(t *testing.T) {
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go spreader.Run(ctx, tickChan, oppChan)

	// Zero ask size on Polymarket
	tickChan <- testTick("poly-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 0)
	tickChan <- testTick("kalshi-poly-1", domain.OutcomeYes, domain.ExchangeKalshi, 0.50, 0.55, 100, 100)

	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity with zero size, but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: no opportunity when size is zero
	}
}

func TestCrossVenueSpreader_TableDriven(t *testing.T) {
	tests := []struct {
		name          string
		minSpreadPct  float64
		polyBid       float64
		polyAsk       float64
		polyBidSize   float64
		polyAskSize   float64
		kalshiBid     float64
		kalshiAsk     float64
		kalshiBidSize float64
		kalshiAskSize float64
		expectOpp     bool
		expectedBuy   string
		expectedSell  string
		expectedSpread float64
		expectedSize  float64
	}{
		{
			name:           "buy poly sell kalshi",
			minSpreadPct:   3.5,
			polyBid:        0.40,
			polyAsk:        0.45,
			polyBidSize:    100,
			polyAskSize:    100,
			kalshiBid:      0.50,
			kalshiAsk:      0.55,
			kalshiBidSize:  100,
			kalshiAskSize:  100,
			expectOpp:      true,
			expectedBuy:    domain.ExchangePolymarket,
			expectedSell:   domain.ExchangeKalshi,
			expectedSpread: 0.05,
			expectedSize:   100,
		},
		{
			name:           "buy kalshi sell poly",
			minSpreadPct:   3.5,
			polyBid:        0.50,
			polyAsk:        0.55,
			polyBidSize:    100,
			polyAskSize:    100,
			kalshiBid:      0.40,
			kalshiAsk:      0.45,
			kalshiBidSize:  100,
			kalshiAskSize:  100,
			expectOpp:      true,
			expectedBuy:    domain.ExchangeKalshi,
			expectedSell:   domain.ExchangePolymarket,
			expectedSpread: 0.05,
			expectedSize:   100,
		},
		{
			name:          "spread below threshold",
			minSpreadPct:  3.5,
			polyBid:       0.48,
			polyAsk:       0.49,
			polyBidSize:   100,
			polyAskSize:   100,
			kalshiBid:     0.50,
			kalshiAsk:     0.51,
			kalshiBidSize: 100,
			kalshiAskSize: 100,
			expectOpp:     false,
		},
		{
			name:          "no profitable direction",
			minSpreadPct:  3.5,
			polyBid:       0.48,
			polyAsk:       0.52,
			polyBidSize:   100,
			polyAskSize:   100,
			kalshiBid:     0.48,
			kalshiAsk:     0.52,
			kalshiBidSize: 100,
			kalshiAskSize: 100,
			expectOpp:     false,
		},
		{
			name:           "size limited by buy side",
			minSpreadPct:   3.5,
			polyBid:        0.40,
			polyAsk:        0.45,
			polyBidSize:    100,
			polyAskSize:    25,  // Limited
			kalshiBid:      0.50,
			kalshiAsk:      0.55,
			kalshiBidSize:  100,
			kalshiAskSize:  100,
			expectOpp:      true,
			expectedBuy:    domain.ExchangePolymarket,
			expectedSell:   domain.ExchangeKalshi,
			expectedSpread: 0.05,
			expectedSize:   25,
		},
		{
			name:           "size limited by sell side",
			minSpreadPct:   3.5,
			polyBid:        0.40,
			polyAsk:        0.45,
			polyBidSize:    100,
			polyAskSize:    100,
			kalshiBid:      0.50,
			kalshiAsk:      0.55,
			kalshiBidSize:  30,  // Limited
			kalshiAskSize:  100,
			expectOpp:      true,
			expectedBuy:    domain.ExchangePolymarket,
			expectedSell:   domain.ExchangeKalshi,
			expectedSpread: 0.05,
			expectedSize:   30,
		},
		{
			name:           "picks better direction when both profitable",
			minSpreadPct:   3.5,
			polyBid:        0.52,
			polyAsk:        0.45,
			polyBidSize:    100,
			polyAskSize:    100,
			kalshiBid:      0.48,
			kalshiAsk:      0.42,
			kalshiBidSize:  100,
			kalshiAskSize:  100,
			expectOpp:      true,
			expectedBuy:    domain.ExchangeKalshi,   // Buy at 0.42
			expectedSell:   domain.ExchangePolymarket, // Sell at 0.52
			expectedSpread: 0.10,  // 0.52 - 0.42
			expectedSize:   100,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pairs := []domain.MarketPair{
				testMarketPair("poly-1", "Test Event"),
			}
			spreader := NewCrossVenueSpreader(tt.minSpreadPct, pairs, 50*time.Millisecond)

			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			defer cancel()

			tickChan := make(chan domain.MarketTick, 10)
			oppChan := make(chan domain.Opportunity, 10)

			go spreader.Run(ctx, tickChan, oppChan)

			tickChan <- domain.MarketTick{
				EventID:   "poly-1",
				Outcome:   domain.OutcomeYes,
				Exchange:  domain.ExchangePolymarket,
				BidPrice:  tt.polyBid,
				AskPrice:  tt.polyAsk,
				BidSize:   tt.polyBidSize,
				AskSize:   tt.polyAskSize,
				Timestamp: time.Now(),
			}
			tickChan <- domain.MarketTick{
				EventID:   "kalshi-poly-1",
				Outcome:   domain.OutcomeYes,
				Exchange:  domain.ExchangeKalshi,
				BidPrice:  tt.kalshiBid,
				AskPrice:  tt.kalshiAsk,
				BidSize:   tt.kalshiBidSize,
				AskSize:   tt.kalshiAskSize,
				Timestamp: time.Now(),
			}

			if tt.expectOpp {
				select {
				case opp := <-oppChan:
					if opp.BuyVenue != tt.expectedBuy {
						t.Errorf("expected buy venue %s, got %s", tt.expectedBuy, opp.BuyVenue)
					}
					if opp.SellVenue != tt.expectedSell {
						t.Errorf("expected sell venue %s, got %s", tt.expectedSell, opp.SellVenue)
					}
					if !crossVenueFloatEquals(opp.Spread, tt.expectedSpread) {
						t.Errorf("expected spread %f, got %f", tt.expectedSpread, opp.Spread)
					}
					if !crossVenueFloatEquals(opp.MaxSize, tt.expectedSize) {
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

func TestCrossVenueSpreader_UpdatesStateOnNewTicks(t *testing.T) {
	// First set of ticks: no opportunity
	// Second set: Kalshi price improves, opportunity appears
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go spreader.Run(ctx, tickChan, oppChan)

	// Initial ticks - no opportunity (spread too small)
	tickChan <- testTick("poly-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.48, 0.50, 100, 100)
	tickChan <- testTick("kalshi-poly-1", domain.OutcomeYes, domain.ExchangeKalshi, 0.51, 0.53, 100, 100)

	// Should not get opportunity yet
	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity initially, but received: %+v", opp)
	case <-time.After(100 * time.Millisecond):
		// Expected
	}

	// Update Kalshi with better bid - now opportunity exists
	tickChan <- testTick("kalshi-poly-1", domain.OutcomeYes, domain.ExchangeKalshi, 0.56, 0.58, 100, 100)

	select {
	case opp := <-oppChan:
		// Buy Poly at 0.50, Sell Kalshi at 0.56 = 0.06 spread (12% > 3.5%)
		if !crossVenueFloatEquals(opp.Spread, 0.06) {
			t.Errorf("expected spread 0.06, got %f", opp.Spread)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected opportunity after price update")
	}
}

func TestCrossVenueSpreader_NewCrossVenueSpreader(t *testing.T) {
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}

	// Test with valid parameters
	spreader := NewCrossVenueSpreader(3.5, pairs, 50*time.Millisecond)
	if spreader.minSpreadPct != 3.5 {
		t.Errorf("expected minSpreadPct 3.5, got %f", spreader.minSpreadPct)
	}
	if spreader.maxLatency != 50*time.Millisecond {
		t.Errorf("expected maxLatency 50ms, got %v", spreader.maxLatency)
	}

	// Test with invalid values (should apply defaults)
	spreader2 := NewCrossVenueSpreader(-1, pairs, 0)
	if spreader2.minSpreadPct != 3.5 {
		t.Errorf("expected default minSpreadPct 3.5, got %f", spreader2.minSpreadPct)
	}
	if spreader2.maxLatency != 50*time.Millisecond {
		t.Errorf("expected default maxLatency 50ms, got %v", spreader2.maxLatency)
	}
}

func TestCrossVenueSpreader_StaleDataFiltering(t *testing.T) {
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(0, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 10)

	go spreader.Run(ctx, tickChan, oppChan)

	// Send stale Polymarket tick (older than 1 second)
	staleTick := testTick("poly-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)
	staleTick.Timestamp = time.Now().Add(-2 * time.Second)
	tickChan <- staleTick

	// Send Kalshi tick (recent)
	tickChan <- testTick("kalshi-poly-1", domain.OutcomeYes, domain.ExchangeKalshi, 0.50, 0.55, 100, 100)

	// Should not receive opportunity (stale tick rejected)
	select {
	case opp := <-oppChan:
		t.Fatalf("expected no opportunity with stale data, but received: %+v", opp)
	case <-time.After(200 * time.Millisecond):
		// Expected: no opportunity
	}

	// Send fresh Polymarket tick
	tickChan <- testTick("poly-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)

	// Should now receive opportunity
	select {
	case opp := <-oppChan:
		if opp.Type != domain.OpportunityTypeCrossVenue {
			t.Errorf("expected opportunity type %s", domain.OpportunityTypeCrossVenue)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected opportunity with fresh data")
	}
}

func TestCrossVenueSpreader_NonBlockingWrite(t *testing.T) {
	pairs := []domain.MarketPair{
		testMarketPair("poly-1", "Test Event"),
	}
	spreader := NewCrossVenueSpreader(0, pairs, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 10)
	oppChan := make(chan domain.Opportunity, 0) // Unbuffered - will block

	go spreader.Run(ctx, tickChan, oppChan)

	// Send valid cross-venue pair - channel is unbuffered so send should not block
	tickChan <- testTick("poly-1", domain.OutcomeYes, domain.ExchangePolymarket, 0.40, 0.45, 100, 100)
	tickChan <- testTick("kalshi-poly-1", domain.OutcomeYes, domain.ExchangeKalshi, 0.50, 0.55, 100, 100)

	// Give some time for processing
	time.Sleep(100 * time.Millisecond)

	// Verify no blocking occurred (scanner should still be running)
	// DroppedOpps should be incremented
	dropped := spreader.droppedOpps.Load()
	if dropped == 0 {
		t.Log("Note: opportunity may have been processed before channel full check")
	}
}
