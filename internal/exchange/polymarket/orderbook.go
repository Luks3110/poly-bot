// Package polymarket provides thread-safe local orderbook state management.
// Orderbook supports both snapshot (full replacement) and incremental updates.
package polymarket

import (
	"sort"
	"sync"
)

// LocalOrderbook represents the current state of a market's orderbook.
// Thread-safe with sync.RWMutex for concurrent access.
type LocalOrderbook struct {
	Bids     []OrderBookLevel // Sorted descending (highest first)
	Asks     []OrderBookLevel // Sorted ascending (lowest first)
	Sequence uint64           // Last sequence number
	mu       sync.RWMutex      // Read-heavy, write-light
}

// NewLocalOrderbook creates a new empty orderbook.
func NewLocalOrderbook() *LocalOrderbook {
	return &LocalOrderbook{
		Bids:     nil,
		Asks:     nil,
		Sequence: 0,
	}
}

// ApplySnapshot replaces the entire orderbook with a snapshot.
// Sorts bids descending and asks ascending, then limits depth to top 20 levels.
func (ob *LocalOrderbook) ApplySnapshot(snapshot OrderbookSnapshotData) error {
	ob.mu.Lock()
	defer ob.mu.Unlock()

	// Replace entire orderbook
	ob.Bids = snapshot.Bids
	ob.Asks = snapshot.Asks

	// Sort bids descending (highest price first)
	sort.Slice(ob.Bids, func(i, j int) bool {
		return ob.Bids[i].Price > ob.Bids[j].Price
	})

	// Sort asks ascending (lowest price first)
	sort.Slice(ob.Asks, func(i, j int) bool {
		return ob.Asks[i].Price < ob.Asks[j].Price
	})

	// Limit depth to top 20 levels per side
	if len(ob.Bids) > 20 {
		ob.Bids = ob.Bids[:20]
	}
	if len(ob.Asks) > 20 {
		ob.Asks = ob.Asks[:20]
	}

	return nil
}

// ApplyUpdate applies an incremental orderbook update.
// Updates existing price levels or adds new ones.
// Removes price levels with size 0.
func (ob *LocalOrderbook) ApplyUpdate(update OrderbookUpdateData) error {
	ob.mu.Lock()
	defer ob.mu.Unlock()

	// Select side based on update
	var levels *[]OrderBookLevel
	if update.Side == "buy" {
		levels = &ob.Bids
	} else if update.Side == "sell" {
		levels = &ob.Asks
	} else {
		// Invalid side, ignore
		return nil
	}

	// Find existing price level
	found := false
	for i, level := range *levels {
		if level.Price == update.Price {
			found = true
			if update.Size == 0 {
				// Remove price level (size 0)
				*levels = append((*levels)[:i], (*levels)[i+1:]...)
			} else {
				// Update existing level size
				(*levels)[i].Size = update.Size
			}
			break
		}
	}

	// Add new level if not found and size > 0
	if !found && update.Size > 0 {
		*levels = append(*levels, OrderBookLevel{
			Price: update.Price,
			Size:  update.Size,
		})
	}

	// Re-sort based on side
	if update.Side == "buy" {
		// Bids descending
		sort.Slice(*levels, func(i, j int) bool {
			return (*levels)[i].Price > (*levels)[j].Price
		})
	} else {
		// Asks ascending
		sort.Slice(*levels, func(i, j int) bool {
			return (*levels)[i].Price < (*levels)[j].Price
		})
	}

	// Limit depth to top 20 levels
	if len(*levels) > 20 {
		*levels = (*levels)[:20]
	}

	// Update sequence number
	ob.Sequence = update.Sequence

	return nil
}

// GetBestBid returns the highest bid price (best bid).
// Returns nil if orderbook has no bids.
func (ob *LocalOrderbook) GetBestBid() *OrderBookLevel {
	ob.mu.RLock()
	defer ob.mu.RUnlock()

	if len(ob.Bids) == 0 {
		return nil
	}

	return &ob.Bids[0]
}

// GetBestAsk returns the lowest ask price (best ask).
// Returns nil if orderbook has no asks.
func (ob *LocalOrderbook) GetBestAsk() *OrderBookLevel {
	ob.mu.RLock()
	defer ob.mu.RUnlock()

	if len(ob.Asks) == 0 {
		return nil
	}

	return &ob.Asks[0]
}

// GetSpread returns the bid-ask spread.
// Returns 0 if either bid or ask is missing.
func (ob *LocalOrderbook) GetSpread() float64 {
	bid := ob.GetBestBid()
	ask := ob.GetBestAsk()

	if bid == nil || ask == nil {
		return 0
	}

	return ask.Price - bid.Price
}

// GetSpreadPercent returns the spread as a percentage of the bid price.
// Returns 0 if spread is invalid.
func (ob *LocalOrderbook) GetSpreadPercent() float64 {
	bid := ob.GetBestBid()
	ask := ob.GetBestAsk()

	if bid == nil || ask == nil {
		return 0
	}

	spread := ask.Price - bid.Price
	if spread <= 0 {
		return 0
	}

	return (spread / bid.Price) * 100
}

// GetSnapshot returns a copy of the current orderbook state.
// Useful for debugging and export.
func (ob *LocalOrderbook) GetSnapshot() OrderbookSnapshotData {
	ob.mu.RLock()
	defer ob.mu.RUnlock()

	// Deep copy slices to avoid concurrent modification
	bids := make([]OrderBookLevel, len(ob.Bids))
	asks := make([]OrderBookLevel, len(ob.Asks))
	copy(bids, ob.Bids)
	copy(asks, ob.Asks)

	return OrderbookSnapshotData{
		Bids: bids,
		Asks: asks,
	}
}

// GetSequence returns the current sequence number.
func (ob *LocalOrderbook) GetSequence() uint64 {
	ob.mu.RLock()
	defer ob.mu.RUnlock()
	return ob.Sequence
}
