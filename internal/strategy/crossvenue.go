package strategy

import (
	"context"
	"sync"
	"time"

	"github.com/frn-lucas/poly-bot/internal/domain"
)

// CrossVenueSpreader detects arbitrage opportunities across different exchanges.
// It monitors the same outcome (YES or NO) on both Polymarket and Kalshi,
// looking for cases where the buy price on one venue is lower than the sell price
// on the other venue by more than the minimum spread threshold.
type CrossVenueSpreader struct {
	minSpreadPct float64
	pairs        []domain.MarketPair
	pairIndex    map[string]*domain.MarketPair

	// states maps "pairLabel:outcome" to cross-venue state
	mu     sync.RWMutex
	states map[string]*crossVenueState
}

// crossVenueState tracks prices for a single outcome across both venues.
type crossVenueState struct {
	mu         sync.RWMutex
	outcome    string
	pair       *domain.MarketPair
	polymarket *priceState
	kalshi     *priceState
}

// NewCrossVenueSpreader creates a new cross-venue spreader.
// minSpreadPct is the minimum spread percentage (e.g., 3.5 for 3.5%).
// pairs defines the market pairs to monitor across venues.
func NewCrossVenueSpreader(minSpreadPct float64, pairs []domain.MarketPair) *CrossVenueSpreader {
	return &CrossVenueSpreader{
		minSpreadPct: minSpreadPct,
		pairs:        pairs,
		pairIndex:    buildPairIndex(pairs),
		states:       make(map[string]*crossVenueState),
	}
}

// Name returns the strategy name.
func (c *CrossVenueSpreader) Name() string {
	return "cross_venue_spreader"
}

// Run starts the cross-venue spreader.
// It consumes ticks from tickChan and emits opportunities to oppChan.
// Blocks until ctx is cancelled.
func (c *CrossVenueSpreader) Run(ctx context.Context, tickChan <-chan domain.MarketTick, oppChan chan<- domain.Opportunity) {
	for {
		select {
		case <-ctx.Done():
			return
		case tick, ok := <-tickChan:
			if !ok {
				return
			}
			c.processTick(ctx, tick, oppChan)
		}
	}
}

// processTick updates state and checks for cross-venue opportunities.
func (c *CrossVenueSpreader) processTick(ctx context.Context, tick domain.MarketTick, oppChan chan<- domain.Opportunity) {
	if !tick.IsValid() {
		return
	}

	// Find the pair for this event
	pair, ok := c.pairIndex[tick.EventID]
	if !ok {
		return
	}

	// Get or create state for this pair/outcome combination
	stateKey := pair.Label + ":" + tick.Outcome
	if pair.Label == "" {
		stateKey = pair.PolymarketID + ":" + tick.Outcome
	}

	state := c.getOrCreateState(stateKey, tick.Outcome, pair)

	// Update state with new tick
	state.update(tick)

	// Check for cross-venue opportunity
	if opp := c.checkCrossVenue(state, tick); opp != nil {
		trySend(ctx, oppChan, *opp)
	}
}

// getOrCreateState returns the cross-venue state for a key, creating if needed.
func (c *CrossVenueSpreader) getOrCreateState(key, outcome string, pair *domain.MarketPair) *crossVenueState {
	c.mu.RLock()
	state, ok := c.states[key]
	c.mu.RUnlock()

	if ok {
		return state
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	// Double-check after acquiring write lock
	if state, ok = c.states[key]; ok {
		return state
	}

	state = &crossVenueState{
		outcome: outcome,
		pair:    pair,
	}
	c.states[key] = state
	return state
}

// update updates the price state for a venue.
func (s *crossVenueState) update(tick domain.MarketTick) {
	s.mu.Lock()
	defer s.mu.Unlock()

	state := &priceState{
		BidPrice:  tick.BidPrice,
		AskPrice:  tick.AskPrice,
		BidSize:   tick.BidSize,
		AskSize:   tick.AskSize,
		Timestamp: tick.Timestamp,
	}

	switch tick.Exchange {
	case domain.ExchangePolymarket:
		s.polymarket = state
	case domain.ExchangeKalshi:
		s.kalshi = state
	}
}

// getPrices returns the current prices for both venues (may be nil).
func (s *crossVenueState) getPrices() (polymarket, kalshi *priceState) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.polymarket, s.kalshi
}

// checkCrossVenue checks if a cross-venue opportunity exists.
// Returns nil if no opportunity or spread is below threshold.
func (c *CrossVenueSpreader) checkCrossVenue(state *crossVenueState, trigger domain.MarketTick) *domain.Opportunity {
	poly, kalshi := state.getPrices()

	// Need prices from both venues
	if poly == nil || kalshi == nil {
		return nil
	}

	// Check both directions:
	// 1. Buy on Polymarket (pay ask), sell on Kalshi (receive bid)
	// 2. Buy on Kalshi (pay ask), sell on Polymarket (receive bid)

	var buyVenue, sellVenue string
	var buyPrice, sellPrice float64
	var buySize, sellSize float64

	// Direction 1: Buy Poly, Sell Kalshi
	if poly.AskPrice > 0 && kalshi.BidPrice > 0 {
		spread1 := kalshi.BidPrice - poly.AskPrice
		spreadPct1 := (spread1 / poly.AskPrice) * 100

		if spread1 > 0 && spreadPct1 >= c.minSpreadPct {
			buyVenue = domain.ExchangePolymarket
			sellVenue = domain.ExchangeKalshi
			buyPrice = poly.AskPrice
			sellPrice = kalshi.BidPrice
			buySize = poly.AskSize
			sellSize = kalshi.BidSize
		}
	}

	// Direction 2: Buy Kalshi, Sell Poly
	if kalshi.AskPrice > 0 && poly.BidPrice > 0 {
		spread2 := poly.BidPrice - kalshi.AskPrice
		spreadPct2 := (spread2 / kalshi.AskPrice) * 100

		// Only use direction 2 if it's better than direction 1 or direction 1 wasn't viable
		if spread2 > 0 && spreadPct2 >= c.minSpreadPct {
			if buyVenue == "" || spread2 > (sellPrice-buyPrice) {
				buyVenue = domain.ExchangeKalshi
				sellVenue = domain.ExchangePolymarket
				buyPrice = kalshi.AskPrice
				sellPrice = poly.BidPrice
				buySize = kalshi.AskSize
				sellSize = poly.BidSize
			}
		}
	}

	// No viable opportunity found
	if buyVenue == "" {
		return nil
	}

	spread := sellPrice - buyPrice
	maxSize := minFloat64(buySize, sellSize)

	if maxSize <= 0 {
		return nil
	}

	return &domain.Opportunity{
		ID:         generateOpportunityID(domain.OpportunityTypeCrossVenue, state.pair.Label),
		Type:       domain.OpportunityTypeCrossVenue,
		Pair:       state.pair,
		BuyVenue:   buyVenue,
		BuyPrice:   buyPrice,
		SellVenue:  sellVenue,
		SellPrice:  sellPrice,
		Spread:     spread,
		MaxSize:    maxSize,
		DetectedAt: time.Now(),
	}
}
