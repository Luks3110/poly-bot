package strategy

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/frn-lucas/poly-bot/internal/domain"
)

// DutchBookScanner detects Dutch Book arbitrage opportunities on a single exchange.
// A Dutch Book exists when YES bid + NO bid < 1.0, allowing guaranteed profit by
// buying both outcomes for less than $1 while receiving exactly $1 when one resolves.
type DutchBookScanner struct {
	minSpreadPct float64
	pairs        []domain.MarketPair
	pairIndex    map[string]*domain.MarketPair

	// Performance tracking
	maxLatency  time.Duration // Max detection latency threshold
	droppedOpps atomic.Uint64 // Track dropped opportunities

	// states maps "exchange:eventID" to market state
	mu     sync.RWMutex
	states map[string]*marketState
}

// NewDutchBookScanner creates a new Dutch Book scanner.
// minSpreadPct is the minimum spread percentage (e.g., 3.5 for 3.5%).
// maxLatency is the max detection latency (default 50ms if <= 0).
// pairs defines the markets to monitor.
func NewDutchBookScanner(minSpreadPct float64, pairs []domain.MarketPair, maxLatency time.Duration) *DutchBookScanner {
	// Apply defaults for invalid values
	if minSpreadPct <= 0 {
		minSpreadPct = 3.5
	}
	if maxLatency <= 0 {
		maxLatency = 50 * time.Millisecond
	}

	return &DutchBookScanner{
		minSpreadPct: minSpreadPct,
		pairs:        pairs,
		pairIndex:    buildPairIndex(pairs),
		maxLatency:   maxLatency,
		states:       make(map[string]*marketState),
	}
}

// Name returns the strategy name.
func (d *DutchBookScanner) Name() string {
	return "dutch_book_scanner"
}

// Run starts the Dutch Book scanner.
// It consumes ticks from tickChan and emits opportunities to oppChan.
// Blocks until ctx is cancelled.
func (d *DutchBookScanner) Run(ctx context.Context, tickChan <-chan domain.MarketTick, oppChan chan<- domain.Opportunity) {
	for {
		select {
		case <-ctx.Done():
			return
		case tick, ok := <-tickChan:
			if !ok {
				return
			}
			d.processTick(ctx, tick, oppChan)
		}
	}
}

// processTick updates state and checks for Dutch Book opportunities.
func (d *DutchBookScanner) processTick(ctx context.Context, tick domain.MarketTick, oppChan chan<- domain.Opportunity) {
	if !tick.IsValid() {
		return
	}

	// Check for stale data (>1 second old)
	if time.Since(tick.Timestamp) > time.Second {
		return
	}

	// Check if this event is in our watchlist
	if _, ok := d.pairIndex[tick.EventID]; !ok {
		return
	}

	// Measure detection latency
	start := time.Now()

	// Get or create market state for this exchange/event combination
	stateKey := tick.Exchange + ":" + tick.EventID
	state := d.getOrCreateState(stateKey, tick.Exchange, tick.EventID)

	// Update state with new tick
	state.update(tick.Outcome, tick)

	// Check for Dutch Book opportunity
	if opp := d.checkDutchBook(state, tick, time.Since(start)); opp != nil {
		d.emitOpportunity(oppChan, opp)
	}
}

// getOrCreateState returns the market state for a key, creating if needed.
func (d *DutchBookScanner) getOrCreateState(key, exchange, eventID string) *marketState {
	d.mu.RLock()
	state, ok := d.states[key]
	d.mu.RUnlock()

	if ok {
		return state
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	// Double-check after acquiring write lock
	if state, ok = d.states[key]; ok {
		return state
	}

	state = newMarketState(exchange, eventID)
	d.states[key] = state
	return state
}

// checkDutchBook checks if a Dutch Book opportunity exists.
// Returns nil if no opportunity, spread is below threshold, or latency exceeds threshold.
func (d *DutchBookScanner) checkDutchBook(state *marketState, trigger domain.MarketTick, latency time.Duration) *domain.Opportunity {
	yes := state.getYes()
	no := state.getNo()

	// Need both YES and NO prices
	if yes == nil || no == nil {
		return nil
	}

	// Need valid bid prices (we're buying both outcomes)
	if yes.AskPrice <= 0 || no.AskPrice <= 0 {
		return nil
	}

	// Dutch Book condition: cost to buy both < 1.0
	// We pay ask prices when buying
	totalCost := yes.AskPrice + no.AskPrice

	// Guaranteed payout is 1.0, so profit = 1.0 - totalCost
	if totalCost >= 1.0 {
		return nil
	}

	profit := 1.0 - totalCost

	// Check if spread meets minimum threshold
	// Spread as percentage of cost
	spreadPct := (profit / totalCost) * 100
	if spreadPct < d.minSpreadPct {
		return nil
	}

	// Calculate maximum executable size (limited by available liquidity)
	maxSize := minFloat64(yes.AskSize, no.AskSize)
	if maxSize <= 0 {
		return nil
	}

	// Check detection latency threshold
	if latency > d.maxLatency {
		log.Printf("[DutchBookScanner] detection latency %v exceeds threshold %v, dropping opportunity", latency, d.maxLatency)
		return nil
	}

	// Log high latency (early warning before threshold)
	if latency > 25*time.Millisecond {
		log.Printf("[DutchBookScanner] high detection latency %v", latency)
	}

	// Find the pair for this event
	pair := d.pairIndex[trigger.EventID]

	return &domain.Opportunity{
		ID:         generateOpportunityID(domain.OpportunityTypeDutchBook, trigger.EventID),
		Type:       domain.OpportunityTypeDutchBook,
		Pair:       pair,
		BuyVenue:   trigger.Exchange, // Buying YES
		BuyPrice:   yes.AskPrice,
		SellVenue:  trigger.Exchange, // Buying NO (same venue for Dutch Book)
		SellPrice:  no.AskPrice,      // This is actually also a buy, but represents the NO side
		Spread:     profit,
		MaxSize:    maxSize,
		DetectedAt: time.Now(),
	}
}

// emitOpportunity attempts to send an opportunity to the channel without blocking.
// Drops opportunities if the channel is full and tracks dropped count.
func (d *DutchBookScanner) emitOpportunity(oppChan chan<- domain.Opportunity, opp *domain.Opportunity) {
	select {
	case oppChan <- *opp:
		// Successfully sent
	default:
		// Channel full, drop and count
		dropped := d.droppedOpps.Add(1)
		if dropped%100 == 0 {
			log.Printf("[DutchBookScanner] Dropped %d opportunities (channel full)", dropped)
		}
	}
}
