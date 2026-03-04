// Package polymarket provides orderbook state management for multiple markets.
// OrderbookManager coordinates per-market orderbooks, tracks sequence numbers,
// detects gaps, and requests snapshots with rate limiting.
package polymarket

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/frn-lucas/poly-bot/internal/exchange/polymarket/gamma"
)

// OrderbookManager manages multiple per-market orderbooks.
// Thread-safe with sync.RWMutex for concurrent access.
type OrderbookManager struct {
	orderbooks        map[string]*LocalOrderbook // Per-market orderbooks
	sequences         map[string]uint64          // Last sequence per market
	gammaClient       *gamma.Client              // REST client for snapshots
	lastSnapshotTime  map[string]time.Time       // Per-market rate limiting
	mu                sync.RWMutex               // Thread-safe access
	snapshotCooldown  time.Duration              // Cooldown between snapshot requests
}

// NewOrderbookManager creates a new orderbook manager.
// gammaClient is used to request snapshots when gaps are detected.
func NewOrderbookManager(gammaClient *gamma.Client) *OrderbookManager {
	return &OrderbookManager{
		orderbooks:       make(map[string]*LocalOrderbook),
		sequences:        make(map[string]uint64),
		gammaClient:      gammaClient,
		lastSnapshotTime: make(map[string]time.Time),
		snapshotCooldown: 5 * time.Second,
	}
}

// GetOrderbook returns the orderbook for a market, or nil if not found.
// Acquires read lock - safe for concurrent reads.
func (om *OrderbookManager) GetOrderbook(marketID string) *LocalOrderbook {
	om.mu.RLock()
	defer om.mu.RUnlock()

	return om.orderbooks[marketID]
}

// GetOrCreateOrderbook returns the orderbook for a market, creating it if needed.
// Acquires write lock - safe for concurrent access.
func (om *OrderbookManager) GetOrCreateOrderbook(marketID string) *LocalOrderbook {
	om.mu.Lock()
	defer om.mu.Unlock()

	ob, ok := om.orderbooks[marketID]
	if !ok {
		ob = NewLocalOrderbook()
		om.orderbooks[marketID] = ob
		om.sequences[marketID] = 0
	}

	return ob
}

// HandleSnapshot applies a full snapshot to a market's orderbook.
// Updates sequence number if snapshot contains sequence info.
func (om *OrderbookManager) HandleSnapshot(marketID string, snapshot OrderbookSnapshotData) error {
	ob := om.GetOrCreateOrderbook(marketID)

	if err := ob.ApplySnapshot(snapshot); err != nil {
		return fmt.Errorf("orderbook manager: failed to apply snapshot for %s: %w", marketID, err)
	}

	om.mu.Lock()
	// Use snapshot sequence if available, otherwise use orderbook's sequence
	seq := ob.GetSequence()
	if seq > 0 {
		om.sequences[marketID] = seq
	}
	om.mu.Unlock()

	log.Printf("[OrderbookManager] snapshot applied for %s", marketID)
	return nil
}

// HandleUpdate applies an incremental update to a market's orderbook.
// Detects sequence gaps and triggers snapshot request if gap found.
// Returns error if gap detected (update not applied).
func (om *OrderbookManager) HandleUpdate(marketID string, update OrderbookUpdateData) error {
	// Skip gap detection if sequence is 0 (not available in message)
	if update.Sequence == 0 {
		ob := om.GetOrCreateOrderbook(marketID)
		if err := ob.ApplyUpdate(update); err != nil {
			return fmt.Errorf("orderbook manager: failed to apply update for %s: %w", marketID, err)
		}
		return nil
	}

	// Check for gap
	om.mu.RLock()
	expected := om.sequences[marketID] + 1
	om.mu.RUnlock()

	if update.Sequence != expected {
		log.Printf("[OrderbookManager] gap detected for %s: expected %d, got %d", marketID, expected, update.Sequence)
		if err := om.RequestSnapshot(marketID); err != nil {
			log.Printf("[OrderbookManager] failed to request snapshot for %s: %v", marketID, err)
		}
		return fmt.Errorf("sequence gap detected for %s: expected %d, got %d", marketID, expected, update.Sequence)
	}

	// No gap - apply update
	ob := om.GetOrCreateOrderbook(marketID)
	if err := ob.ApplyUpdate(update); err != nil {
		return fmt.Errorf("orderbook manager: failed to apply update for %s: %w", marketID, err)
	}

	// Update sequence
	om.mu.Lock()
	om.sequences[marketID] = update.Sequence
	om.mu.Unlock()

	return nil
}

// RequestSnapshot requests a fresh orderbook snapshot via REST API.
// Rate limited to 1 request per 5 seconds per market.
// Silently skips if rate limited (not an error condition).
func (om *OrderbookManager) RequestSnapshot(marketID string) error {
	// Check rate limit
	om.mu.RLock()
	lastSnapshot := om.lastSnapshotTime[marketID]
	om.mu.RUnlock()

	if time.Since(lastSnapshot) < om.snapshotCooldown {
		log.Printf("[OrderbookManager] snapshot request rate limited for %s", marketID)
		return nil
	}

	// Update rate limit timestamp
	om.mu.Lock()
	om.lastSnapshotTime[marketID] = time.Now()
	om.mu.Unlock()

	// Request snapshot via REST API
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// For now, use "Yes" as default outcome
	orderbook, err := om.gammaClient.GetOrderBook(ctx, marketID, "Yes")
	if err != nil {
		return fmt.Errorf("orderbook manager: failed to get snapshot for %s: %w", marketID, err)
	}

	// Convert gamma OrderBook to our snapshot format
	snapshot := OrderbookSnapshotData{
		Bids: make([]OrderBookLevel, len(orderbook.Bids)),
		Asks: make([]OrderBookLevel, len(orderbook.Asks)),
	}
	for i, bid := range orderbook.Bids {
		snapshot.Bids[i] = OrderBookLevel{
			Price:  bid.Price,
			Size:   bid.Size,
			Orders: bid.Orders,
		}
	}
	for i, ask := range orderbook.Asks {
		snapshot.Asks[i] = OrderBookLevel{
			Price:  ask.Price,
			Size:   ask.Size,
			Orders: ask.Orders,
		}
	}

	if err := om.HandleSnapshot(marketID, snapshot); err != nil {
		return fmt.Errorf("orderbook manager: failed to handle snapshot for %s: %w", marketID, err)
	}

	return nil
}

// GetSequence returns the last sequence number for a market.
func (om *OrderbookManager) GetSequence(marketID string) uint64 {
	om.mu.RLock()
	defer om.mu.RUnlock()

	return om.sequences[marketID]
}

// GetMarkets returns all market IDs with active orderbooks.
func (om *OrderbookManager) GetMarkets() []string {
	om.mu.RLock()
	defer om.mu.RUnlock()

	markets := make([]string, 0, len(om.orderbooks))
	for marketID := range om.orderbooks {
		markets = append(markets, marketID)
	}

	return markets
}
