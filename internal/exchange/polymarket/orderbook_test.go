// Package polymarket provides tests for local orderbook state management.
package polymarket

import (
	"sync"
	"testing"
)

func TestOrderbookApplySnapshot(t *testing.T) {
	ob := NewLocalOrderbook()

	snapshot := OrderbookSnapshotData{
		Bids: []OrderBookLevel{
			{Price: 0.65, Size: 100, Orders: 2},
			{Price: 0.60, Size: 200, Orders: 3},
		},
		Asks: []OrderBookLevel{
			{Price: 0.70, Size: 150, Orders: 1},
			{Price: 0.75, Size: 100, Orders: 2},
		},
	}

	err := ob.ApplySnapshot(snapshot)
	if err != nil {
		t.Fatalf("ApplySnapshot() error = %v", err)
	}

	// Verify bids replaced (not appended)
	if len(ob.Bids) != 2 {
		t.Errorf("ApplySnapshot() Bids length = %v, want 2", len(ob.Bids))
	}

	// Verify asks replaced
	if len(ob.Asks) != 2 {
		t.Errorf("ApplySnapshot() Asks length = %v, want 2", len(ob.Asks))
	}

	// Verify sorted correctly (bids descending, asks ascending)
	if ob.Bids[0].Price != 0.65 {
		t.Errorf("ApplySnapshot() Bids[0].Price = %v, want 0.65 (highest first)", ob.Bids[0].Price)
	}
	if ob.Bids[1].Price != 0.60 {
		t.Errorf("ApplySnapshot() Bids[1].Price = %v, want 0.60", ob.Bids[1].Price)
	}
	if ob.Asks[0].Price != 0.70 {
		t.Errorf("ApplySnapshot() Asks[0].Price = %v, want 0.70 (lowest first)", ob.Asks[0].Price)
	}
	if ob.Asks[1].Price != 0.75 {
		t.Errorf("ApplySnapshot() Asks[1].Price = %v, want 0.75", ob.Asks[1].Price)
	}
}

func TestOrderbookApplyUpdate(t *testing.T) {
	ob := NewLocalOrderbook()

	// Initialize with snapshot
	snapshot := OrderbookSnapshotData{
		Bids: []OrderBookLevel{{Price: 0.60, Size: 200}},
		Asks: []OrderBookLevel{{Price: 0.70, Size: 150}},
	}
	ob.ApplySnapshot(snapshot)

	// Test update existing level (modify size)
	update := OrderbookUpdateData{
		Side:     "buy",
		Price:    0.60,
		Size:     300,
		Sequence: 1,
	}

	err := ob.ApplyUpdate(update)
	if err != nil {
		t.Fatalf("ApplyUpdate() error = %v", err)
	}

	// Verify level updated (not added)
	if len(ob.Bids) != 1 {
		t.Errorf("ApplyUpdate() Bids length = %v, want 1", len(ob.Bids))
	}
	if ob.Bids[0].Size != 300 {
		t.Errorf("ApplyUpdate() Bids[0].Size = %v, want 300", ob.Bids[0].Size)
	}

	// Verify sequence updated
	if ob.Sequence != 1 {
		t.Errorf("ApplyUpdate() Sequence = %v, want 1", ob.Sequence)
	}

	// Test update with size=0 (remove level)
	updateRemove := OrderbookUpdateData{
		Side:     "sell",
		Price:    0.70,
		Size:     0,
		Sequence: 2,
	}

	err = ob.ApplyUpdate(updateRemove)
	if err != nil {
		t.Fatalf("ApplyUpdate() error = %v", err)
	}

	// Verify level removed
	if len(ob.Asks) != 0 {
		t.Errorf("ApplyUpdate() Asks length = %v, want 0 (removed)", len(ob.Asks))
	}
}

func TestConcurrentAccess(t *testing.T) {
	ob := NewLocalOrderbook()

	// Initialize with snapshot
	snapshot := OrderbookSnapshotData{
		Bids: []OrderBookLevel{{Price: 0.60, Size: 200}},
		Asks: []OrderBookLevel{{Price: 0.70, Size: 150}},
	}
	ob.ApplySnapshot(snapshot)

	var wg sync.WaitGroup

	// Launch 10 goroutines calling ApplyUpdate
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			update := OrderbookUpdateData{
				Side:     "buy",
				Price:    0.60 + float64(i)*0.01,
				Size:     float64(i) * 100,
				Sequence: uint64(i),
			}
			ob.ApplyUpdate(update)
		}()
	}

	// Launch 10 goroutines calling GetBestBid
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			bid := ob.GetBestBid()
			if bid == nil {
				t.Error("GetBestBid() returned nil during concurrent access")
			}
		}()
	}

	// Wait for completion
	wg.Wait()

	// Verify orderbook still valid
	bid := ob.GetBestBid()
	if bid == nil {
		t.Error("GetBestBid() returned nil after concurrent access")
	}
}

func TestDepthLimit(t *testing.T) {
	ob := NewLocalOrderbook()

	// Create snapshot with 30 bids and 30 asks
	bids := make([]OrderBookLevel, 30)
	asks := make([]OrderBookLevel, 30)
	for i := 0; i < 30; i++ {
		bids[i] = OrderBookLevel{Price: 0.80 - float64(i)*0.01, Size: 100}
		asks[i] = OrderBookLevel{Price: 0.70 + float64(i)*0.01, Size: 100}
	}

	snapshot := OrderbookSnapshotData{
		Bids: bids,
		Asks: asks,
	}

	err := ob.ApplySnapshot(snapshot)
	if err != nil {
		t.Fatalf("ApplySnapshot() error = %v", err)
	}

	// Verify depth limited to 20
	if len(ob.Bids) != 20 {
		t.Errorf("ApplySnapshot() Bids length = %v, want 20 (depth limited)", len(ob.Bids))
	}
	if len(ob.Asks) != 20 {
		t.Errorf("ApplySnapshot() Asks length = %v, want 20 (depth limited)", len(ob.Asks))
	}

	// Verify top 20 levels kept (based on sorting)
	// Bids should be highest 20 prices (use approximate comparison)
	if ob.Bids[0].Price < 0.799 || ob.Bids[0].Price > 0.801 {
		t.Errorf("ApplySnapshot() Bids[0].Price = %v, want ~0.80 (highest)", ob.Bids[0].Price)
	}
	if ob.Bids[19].Price < 0.609 || ob.Bids[19].Price > 0.611 {
		t.Errorf("ApplySnapshot() Bids[19].Price = %v, want ~0.61", ob.Bids[19].Price)
	}

	// Asks should be lowest 20 prices (use approximate comparison)
	if ob.Asks[0].Price < 0.699 || ob.Asks[0].Price > 0.701 {
		t.Errorf("ApplySnapshot() Asks[0].Price = %v, want ~0.70 (lowest)", ob.Asks[0].Price)
	}
	if ob.Asks[19].Price < 0.889 || ob.Asks[19].Price > 0.891 {
		t.Errorf("ApplySnapshot() Asks[19].Price = %v, want ~0.89", ob.Asks[19].Price)
	}
}

func TestGetSpread(t *testing.T) {
	ob := NewLocalOrderbook()

	// Create orderbook with bid at 0.60, ask at 0.65
	snapshot := OrderbookSnapshotData{
		Bids: []OrderBookLevel{{Price: 0.60, Size: 200}},
		Asks: []OrderBookLevel{{Price: 0.65, Size: 150}},
	}
	ob.ApplySnapshot(snapshot)

	spread := ob.GetSpread()
	// Use approximate comparison due to floating point precision
	if spread < 0.049 || spread > 0.051 {
		t.Errorf("GetSpread() = %v, want ~0.05", spread)
	}
}

func TestGetSpreadPercent(t *testing.T) {
	ob := NewLocalOrderbook()

	// Create orderbook with bid at 0.60, ask at 0.65
	snapshot := OrderbookSnapshotData{
		Bids: []OrderBookLevel{{Price: 0.60, Size: 200}},
		Asks: []OrderBookLevel{{Price: 0.65, Size: 150}},
	}
	ob.ApplySnapshot(snapshot)

	spreadPercent := ob.GetSpreadPercent()
	// Use approximate comparison due to floating point precision
	// Expected: (0.05 / 0.60) * 100 ≈ 8.33%
	if spreadPercent < 8.33 || spreadPercent > 8.34 {
		t.Errorf("GetSpreadPercent() = %v, want ~8.33%%", spreadPercent)
	}
}

func TestEmptyOrderbook(t *testing.T) {
	ob := NewLocalOrderbook()

	// Test GetBestBid on empty orderbook
	bid := ob.GetBestBid()
	if bid != nil {
		t.Error("GetBestBid() should return nil for empty orderbook")
	}

	// Test GetBestAsk on empty orderbook
	ask := ob.GetBestAsk()
	if ask != nil {
		t.Error("GetBestAsk() should return nil for empty orderbook")
	}

	// Test GetSpread on empty orderbook
	spread := ob.GetSpread()
	if spread != 0 {
		t.Errorf("GetSpread() = %v, want 0 for empty orderbook", spread)
	}

	// Test GetSpreadPercent on empty orderbook
	spreadPercent := ob.GetSpreadPercent()
	if spreadPercent != 0 {
		t.Errorf("GetSpreadPercent() = %v, want 0 for empty orderbook", spreadPercent)
	}
}

func TestGetBestBid(t *testing.T) {
	ob := NewLocalOrderbook()

	snapshot := OrderbookSnapshotData{
		Bids: []OrderBookLevel{
			{Price: 0.65, Size: 100},
			{Price: 0.60, Size: 200},
			{Price: 0.70, Size: 50},
		},
	}
	ob.ApplySnapshot(snapshot)

	bid := ob.GetBestBid()
	if bid == nil {
		t.Fatal("GetBestBid() returned nil")
	}

	// Best bid should be highest price
	if bid.Price != 0.70 {
		t.Errorf("GetBestBid() Price = %v, want 0.70 (highest)", bid.Price)
	}
	if bid.Size != 50 {
		t.Errorf("GetBestBid() Size = %v, want 50", bid.Size)
	}
}

func TestGetBestAsk(t *testing.T) {
	ob := NewLocalOrderbook()

	snapshot := OrderbookSnapshotData{
		Asks: []OrderBookLevel{
			{Price: 0.75, Size: 100},
			{Price: 0.70, Size: 200},
			{Price: 0.65, Size: 150},
		},
	}
	ob.ApplySnapshot(snapshot)

	ask := ob.GetBestAsk()
	if ask == nil {
		t.Fatal("GetBestAsk() returned nil")
	}

	// Best ask should be lowest price
	if ask.Price != 0.65 {
		t.Errorf("GetBestAsk() Price = %v, want 0.65 (lowest)", ask.Price)
	}
	if ask.Size != 150 {
		t.Errorf("GetBestAsk() Size = %v, want 150", ask.Size)
	}
}

func TestGetSnapshot(t *testing.T) {
	ob := NewLocalOrderbook()

	snapshot := OrderbookSnapshotData{
		Bids: []OrderBookLevel{{Price: 0.60, Size: 200}},
		Asks: []OrderBookLevel{{Price: 0.70, Size: 150}},
	}
	ob.ApplySnapshot(snapshot)

	// Get snapshot copy
	copiedSnapshot := ob.GetSnapshot()

	// Verify copy has same data
	if len(copiedSnapshot.Bids) != len(snapshot.Bids) {
		t.Errorf("GetSnapshot() Bids length mismatch")
	}
	if len(copiedSnapshot.Asks) != len(snapshot.Asks) {
		t.Errorf("GetSnapshot() Asks length mismatch")
	}

	// Modify original and verify copy is unaffected
	ob.ApplySnapshot(OrderbookSnapshotData{
		Bids: []OrderBookLevel{{Price: 0.50, Size: 100}},
		Asks: []OrderBookLevel{{Price: 0.80, Size: 100}},
	})

	// Verify copy still has old data
	if copiedSnapshot.Bids[0].Price != 0.60 {
		t.Error("GetSnapshot() copy should be deep copy, not reference")
	}
}

func TestGetSequence(t *testing.T) {
	ob := NewLocalOrderbook()

	// Initial sequence should be 0
	if seq := ob.GetSequence(); seq != 0 {
		t.Errorf("GetSequence() = %v, want 0 initially", seq)
	}

	// Apply update with sequence 100
	update := OrderbookUpdateData{
		Side:     "buy",
		Price:    0.60,
		Size:     200,
		Sequence: 100,
	}
	ob.ApplyUpdate(update)

	// Sequence should be 100
	if seq := ob.GetSequence(); seq != 100 {
		t.Errorf("GetSequence() = %v, want 100 after update", seq)
	}
}

func TestApplyUpdateNewLevel(t *testing.T) {
	ob := NewLocalOrderbook()

	// Initialize with snapshot
	snapshot := OrderbookSnapshotData{
		Bids: []OrderBookLevel{{Price: 0.60, Size: 200}},
	}
	ob.ApplySnapshot(snapshot)

	// Add new level with size > 0
	update := OrderbookUpdateData{
		Side:     "buy",
		Price:    0.65, // New price
		Size:     300,
		Sequence: 1,
	}

	err := ob.ApplyUpdate(update)
	if err != nil {
		t.Fatalf("ApplyUpdate() error = %v", err)
	}

	// Verify new level added
	if len(ob.Bids) != 2 {
		t.Errorf("ApplyUpdate() Bids length = %v, want 2 (new level added)", len(ob.Bids))
	}

	// Verify sorted correctly
	if ob.Bids[0].Price != 0.65 {
		t.Errorf("ApplyUpdate() Bids[0].Price = %v, want 0.65 (highest)", ob.Bids[0].Price)
	}
	if ob.Bids[1].Price != 0.60 {
		t.Errorf("ApplyUpdate() Bids[1].Price = %v, want 0.60", ob.Bids[1].Price)
	}
}

func TestApplyUpdateInvalidSide(t *testing.T) {
	ob := NewLocalOrderbook()

	// Initialize with snapshot
	snapshot := OrderbookSnapshotData{
		Bids: []OrderBookLevel{{Price: 0.60, Size: 200}},
		Asks: []OrderBookLevel{{Price: 0.70, Size: 150}},
	}
	ob.ApplySnapshot(snapshot)

	// Apply update with invalid side
	update := OrderbookUpdateData{
		Side:     "invalid",
		Price:    0.65,
		Size:     300,
		Sequence: 1,
	}

	err := ob.ApplyUpdate(update)
	if err != nil {
		t.Fatalf("ApplyUpdate() error = %v", err)
	}

	// Verify orderbook unchanged
	if len(ob.Bids) != 1 {
		t.Errorf("ApplyUpdate() Bids should be unchanged with invalid side")
	}
	if len(ob.Asks) != 1 {
		t.Errorf("ApplyUpdate() Asks should be unchanged with invalid side")
	}
}

func TestApplyUpdateSizeZeroNotFound(t *testing.T) {
	ob := NewLocalOrderbook()

	// Initialize with snapshot
	snapshot := OrderbookSnapshotData{
		Bids: []OrderBookLevel{{Price: 0.60, Size: 200}},
	}
	ob.ApplySnapshot(snapshot)

	// Apply update with size=0 for non-existent price (should be idempotent no-op)
	update := OrderbookUpdateData{
		Side:     "buy",
		Price:    0.65, // Price doesn't exist
		Size:     0,
		Sequence: 1,
	}

	err := ob.ApplyUpdate(update)
	if err != nil {
		t.Fatalf("ApplyUpdate() error = %v", err)
	}

	// Verify orderbook unchanged (idempotent operation)
	if len(ob.Bids) != 1 {
		t.Errorf("ApplyUpdate() Bids should be unchanged for non-existent level with size=0")
	}
}
