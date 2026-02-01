// Package strategy implements arbitrage detection strategies for the trading engine.
// Strategies consume market ticks from a shared channel and emit opportunities
// when profitable trades are detected.
package strategy

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/frn-lucas/poly-bot/internal/domain"
)

// Strategy defines the interface for arbitrage detection strategies.
// Implementations run as goroutines, consuming market ticks and emitting opportunities.
type Strategy interface {
	// Run starts the strategy, consuming ticks and emitting opportunities.
	// It blocks until the context is cancelled.
	// tickChan provides market data updates.
	// oppChan receives detected arbitrage opportunities.
	Run(ctx context.Context, tickChan <-chan domain.MarketTick, oppChan chan<- domain.Opportunity)

	// Name returns the strategy name for logging/identification.
	Name() string
}

// priceState holds the latest bid/ask prices for a specific outcome.
type priceState struct {
	BidPrice  float64
	AskPrice  float64
	BidSize   float64
	AskSize   float64
	Timestamp time.Time
}

// marketState holds price states for both YES and NO outcomes on a single exchange.
type marketState struct {
	mu       sync.RWMutex
	yes      *priceState
	no       *priceState
	exchange string
	eventID  string
}

// newMarketState creates a new market state for tracking prices.
func newMarketState(exchange, eventID string) *marketState {
	return &marketState{
		exchange: exchange,
		eventID:  eventID,
	}
}

// update updates the price state for an outcome.
func (m *marketState) update(outcome string, tick domain.MarketTick) {
	m.mu.Lock()
	defer m.mu.Unlock()

	state := &priceState{
		BidPrice:  tick.BidPrice,
		AskPrice:  tick.AskPrice,
		BidSize:   tick.BidSize,
		AskSize:   tick.AskSize,
		Timestamp: tick.Timestamp,
	}

	switch outcome {
	case domain.OutcomeYes:
		m.yes = state
	case domain.OutcomeNo:
		m.no = state
	}
}

// getYes returns the current YES price state (nil if not set).
func (m *marketState) getYes() *priceState {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.yes
}

// getNo returns the current NO price state (nil if not set).
func (m *marketState) getNo() *priceState {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.no
}

// generateOpportunityID creates a unique ID for an opportunity.
func generateOpportunityID(strategyType, eventID string) string {
	return fmt.Sprintf("%s-%s-%d", strategyType, eventID, time.Now().UnixNano())
}

// trySend attempts to send an opportunity to the channel without blocking.
// Returns true if sent, false if channel is full.
func trySend(ctx context.Context, oppChan chan<- domain.Opportunity, opp domain.Opportunity) bool {
	select {
	case oppChan <- opp:
		return true
	case <-ctx.Done():
		return false
	default:
		// Channel full, drop the opportunity to avoid blocking
		return false
	}
}

// buildPairIndex creates a map from event IDs to MarketPairs for quick lookup.
func buildPairIndex(pairs []domain.MarketPair) map[string]*domain.MarketPair {
	index := make(map[string]*domain.MarketPair, len(pairs)*2)
	for i := range pairs {
		pair := &pairs[i]
		if pair.PolymarketID != "" {
			index[pair.PolymarketID] = pair
		}
		if pair.KalshiTicker != "" {
			index[pair.KalshiTicker] = pair
		}
	}
	return index
}

// minFloat64 returns the smaller of two float64 values.
func minFloat64(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
