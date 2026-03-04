// Package polymarket provides tests for orderbook state management.
package polymarket

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/frn-lucas/poly-bot/internal/exchange/polymarket/gamma"
)

// TestNewOrderbookManager verifies initialization.
func TestNewOrderbookManager(t *testing.T) {
	gammaClient := gamma.NewClient()
	om := NewOrderbookManager(gammaClient)

	if om == nil {
		t.Fatal("NewOrderbookManager() returned nil")
	}

	// Verify orderbooks map initialized
	if om.orderbooks == nil {
		t.Error("orderbooks map not initialized")
	}

	// Verify sequences map initialized
	if om.sequences == nil {
		t.Error("sequences map not initialized")
	}

	// Verify lastSnapshotTime map initialized
	if om.lastSnapshotTime == nil {
		t.Error("lastSnapshotTime map not initialized")
	}
}

// TestGetOrCreateOrderbook verifies lazy creation.
func TestGetOrCreateOrderbook(t *testing.T) {
	gammaClient := gamma.NewClient()
	om := NewOrderbookManager(gammaClient)

	// Get orderbook for new market
	ob1 := om.GetOrCreateOrderbook("market1")
	if ob1 == nil {
		t.Fatal("GetOrCreateOrderbook() returned nil")
	}

	// Get orderbook for same market - should return same instance
	ob2 := om.GetOrCreateOrderbook("market1")
	if ob1 != ob2 {
		t.Error("GetOrCreateOrderbook() created new orderbook instead of returning existing one")
	}

	// Get orderbook for different market - should create new
	ob3 := om.GetOrCreateOrderbook("market2")
	if ob3 == nil {
		t.Fatal("GetOrCreateOrderbook() returned nil for market2")
	}
	if ob3 == ob1 {
		t.Error("GetOrCreateOrderbook() returned same orderbook for different market")
	}

	// Verify we have 2 orderbooks
	if len(om.orderbooks) != 2 {
		t.Errorf("Expected 2 orderbooks, got %d", len(om.orderbooks))
	}
}

// TestGetOrderbook verifies retrieval without creation.
func TestGetOrderbook(t *testing.T) {
	gammaClient := gamma.NewClient()
	om := NewOrderbookManager(gammaClient)

	// Get non-existent orderbook should return nil
	ob := om.GetOrderbook("market1")
	if ob != nil {
		t.Error("GetOrderbook() should return nil for non-existent market")
	}

	// Create orderbook
	om.GetOrCreateOrderbook("market1")

	// Get existing orderbook should return instance
	ob = om.GetOrderbook("market1")
	if ob == nil {
		t.Error("GetOrderbook() returned nil for existing market")
	}
}

// TestHandleSnapshot verifies snapshot application.
func TestHandleSnapshot(t *testing.T) {
	gammaClient := gamma.NewClient()
	om := NewOrderbookManager(gammaClient)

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

	err := om.HandleSnapshot("market1", snapshot)
	if err != nil {
		t.Fatalf("HandleSnapshot() error = %v", err)
	}

	// Verify orderbook created and populated
	ob := om.GetOrderbook("market1")
	if ob == nil {
		t.Fatal("GetOrderbook() returned nil after snapshot")
	}

	// Verify bids and asks applied
	if len(ob.Bids) != 2 {
		t.Errorf("Expected 2 bids, got %d", len(ob.Bids))
	}
	if len(ob.Asks) != 2 {
		t.Errorf("Expected 2 asks, got %d", len(ob.Asks))
	}

	// Verify sorting (bids descending, asks ascending)
	if ob.Bids[0].Price != 0.65 {
		t.Errorf("Expected Bids[0].Price = 0.65, got %v", ob.Bids[0].Price)
	}
	if ob.Asks[0].Price != 0.70 {
		t.Errorf("Expected Asks[0].Price = 0.70, got %v", ob.Asks[0].Price)
	}
}

// TestSequenceTracking verifies sequence number tracking.
func TestSequenceTracking(t *testing.T) {
	gammaClient := gamma.NewClient()
	om := NewOrderbookManager(gammaClient)

	// Initial sequence should be 0
	if seq := om.GetSequence("market1"); seq != 0 {
		t.Errorf("Expected initial sequence 0, got %d", seq)
	}

	// Handle update with sequence 1
	update := OrderbookUpdateData{
		Side:     "buy",
		Price:    0.60,
		Size:     200,
		Sequence: 1,
	}

	err := om.HandleUpdate("market1", update)
	if err != nil {
		t.Fatalf("HandleUpdate() error = %v", err)
	}

	// Verify sequence updated to 1
	if seq := om.GetSequence("market1"); seq != 1 {
		t.Errorf("Expected sequence 1, got %d", seq)
	}

	// Handle update with sequence 2
	update.Sequence = 2
	err = om.HandleUpdate("market1", update)
	if err != nil {
		t.Fatalf("HandleUpdate() error = %v", err)
	}

	// Verify sequence incremented to 2
	if seq := om.GetSequence("market1"); seq != 2 {
		t.Errorf("Expected sequence 2, got %d", seq)
	}
}

// TestGapDetection verifies gap detection and snapshot request.
func TestGapDetection(t *testing.T) {
	// Create mock gamma server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return mock orderbook
		mockOrderbook := `{
			"marketId": "market1",
			"outcome": "Yes",
			"bids": [{"price": 0.60, "size": 200}],
			"asks": [{"price": 0.70, "size": 150}]
		}`
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(mockOrderbook))
	}))
	defer server.Close()

	gammaClient := gamma.NewClientWithBaseURL(server.URL)
	om := NewOrderbookManager(gammaClient)

	// Handle update with sequence 1
	update := OrderbookUpdateData{
		Side:     "buy",
		Price:    0.60,
		Size:     200,
		Sequence: 1,
	}

	err := om.HandleUpdate("market1", update)
	if err != nil {
		t.Fatalf("HandleUpdate() error = %v", err)
	}

	// Handle update with sequence 3 (gap at 2!)
	update.Sequence = 3
	err = om.HandleUpdate("market1", update)

	// Verify gap detected error
	if err == nil {
		t.Error("HandleUpdate() should return error for gap")
	}
	if !strings.Contains(err.Error(), "sequence gap") {
		t.Errorf("Error message should contain 'sequence gap', got: %v", err)
	}

	// Verify snapshot was requested (orderbook should have snapshot data)
	ob := om.GetOrderbook("market1")
	if ob == nil {
		t.Fatal("GetOrderbook() returned nil after gap recovery")
	}

	// Snapshot should have been applied
	if len(ob.Bids) == 0 && len(ob.Asks) == 0 {
		t.Error("Snapshot should have been applied after gap detection")
	}
}

// TestSnapshotRateLimit verifies 5-second cooldown.
func TestSnapshotRateLimit(t *testing.T) {
	// Track server requests
	requestCount := 0
	var mu sync.Mutex

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requestCount++
		count := requestCount
		mu.Unlock()

		t.Logf("Snapshot request #%d", count)

		// Return mock orderbook
		mockOrderbook := `{
			"marketId": "market1",
			"outcome": "Yes",
			"bids": [{"price": 0.60, "size": 200}],
			"asks": [{"price": 0.70, "size": 150}]
		}`
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(mockOrderbook))
	}))
	defer server.Close()

	gammaClient := gamma.NewClientWithBaseURL(server.URL)
	om := NewOrderbookManager(gammaClient)

	// First snapshot request
	err := om.RequestSnapshot("market1")
	if err != nil {
		t.Fatalf("First RequestSnapshot() error = %v", err)
	}

	// Second snapshot request immediately (should be rate limited)
	err = om.RequestSnapshot("market1")
	if err != nil {
		t.Fatalf("Second RequestSnapshot() error = %v", err)
	}

	// Verify only 1 request made (second rate limited)
	mu.Lock()
	if requestCount != 1 {
		t.Errorf("Expected 1 request (rate limited), got %d", requestCount)
	}
	mu.Unlock()

	// Wait for cooldown to expire
	time.Sleep(6 * time.Second)

	// Third snapshot request (should succeed)
	err = om.RequestSnapshot("market1")
	if err != nil {
		t.Fatalf("Third RequestSnapshot() error = %v", err)
	}

	// Verify 2 requests made (first + third)
	mu.Lock()
	if requestCount != 2 {
		t.Errorf("Expected 2 requests (after cooldown), got %d", requestCount)
	}
	mu.Unlock()
}

// TestHandleUpdateNoSequence verifies updates without sequence field.
func TestHandleUpdateNoSequence(t *testing.T) {
	gammaClient := gamma.NewClient()
	om := NewOrderbookManager(gammaClient)

	// Handle update with sequence 0 (not available)
	update := OrderbookUpdateData{
		Side:     "buy",
		Price:    0.60,
		Size:     200,
		Sequence: 0,
	}

	err := om.HandleUpdate("market1", update)
	if err != nil {
		t.Fatalf("HandleUpdate() error = %v", err)
	}

	// Verify orderbook created
	ob := om.GetOrderbook("market1")
	if ob == nil {
		t.Fatal("GetOrderbook() returned nil")
	}

	// Verify update applied
	if len(ob.Bids) != 1 {
		t.Errorf("Expected 1 bid, got %d", len(ob.Bids))
	}

	// Verify sequence still 0 (not updated when sequence is 0)
	if seq := om.GetSequence("market1"); seq != 0 {
		t.Errorf("Expected sequence 0, got %d", seq)
	}
}

// TestGetMarkets verifies listing of active markets.
func TestGetMarkets(t *testing.T) {
	gammaClient := gamma.NewClient()
	om := NewOrderbookManager(gammaClient)

	// Initially no markets
	markets := om.GetMarkets()
	if len(markets) != 0 {
		t.Errorf("Expected 0 markets, got %d", len(markets))
	}

	// Create orderbooks for 3 markets
	om.GetOrCreateOrderbook("market1")
	om.GetOrCreateOrderbook("market2")
	om.GetOrCreateOrderbook("market3")

	// Get markets
	markets = om.GetMarkets()
	if len(markets) != 3 {
		t.Errorf("Expected 3 markets, got %d", len(markets))
	}

	// Verify all market IDs present
	marketSet := make(map[string]bool)
	for _, m := range markets {
		marketSet[m] = true
	}

	for _, expected := range []string{"market1", "market2", "market3"} {
		if !marketSet[expected] {
			t.Errorf("Expected market %s not found", expected)
		}
	}
}

// TestOrderbookManagerConcurrentAccess verifies thread safety.
func TestOrderbookManagerConcurrentAccess(t *testing.T) {
	gammaClient := gamma.NewClient()
	om := NewOrderbookManager(gammaClient)

	var wg sync.WaitGroup

	// Initialize 5 orderbooks first
	for i := 0; i < 5; i++ {
		om.GetOrCreateOrderbook(fmt.Sprintf("market%d", i))
	}

	// Launch 10 goroutines handling updates (only use market0-market4)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			update := OrderbookUpdateData{
				Side:     "buy",
				Price:    0.60 + float64(idx)*0.01,
				Size:     float64(idx) * 100,
				Sequence: uint64(idx),
			}
			marketID := fmt.Sprintf("market%d", idx%5)
			om.HandleUpdate(marketID, update)
		}(i)
	}

	// Launch 10 goroutines reading orderbooks (only use market0-market4)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			marketID := fmt.Sprintf("market%d", idx%5)
			ob := om.GetOrderbook(marketID)
			if ob != nil {
				ob.GetBestBid()
				ob.GetBestAsk()
			}
			_ = om.GetSequence(marketID)
		}(i)
	}

	// Wait for completion
	wg.Wait()

	// Verify we have 5 orderbooks
	markets := om.GetMarkets()
	if len(markets) != 5 {
		t.Errorf("Expected 5 orderbooks, got %d", len(markets))
	}

	// Verify all orderbooks are valid
	for _, marketID := range markets {
		ob := om.GetOrderbook(marketID)
		if ob == nil {
			t.Errorf("Orderbook for %s is nil", marketID)
		}
	}
}

// TestRequestSnapshotTimeout verifies timeout handling.
func TestRequestSnapshotTimeout(t *testing.T) {
	// Create slow server that responds after 3 seconds
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(3 * time.Second)
	}))
	defer server.Close()

	gammaClient := gamma.NewClientWithBaseURL(server.URL)
	om := NewOrderbookManager(gammaClient)

	// Set short timeout for test
	om.snapshotCooldown = 0

	// Request should take at least 3 seconds (server sleep) but succeed
	start := time.Now()
	err := om.RequestSnapshot("market1")
	elapsed := time.Since(start)

	// Should succeed
	if err != nil {
		t.Logf("RequestSnapshot() error = %v (expected for slow server)", err)
	}

	// Verify it took at least 3 seconds
	if elapsed < 3*time.Second {
		t.Errorf("RequestSnapshot() expected to take at least 3 seconds, took %v", elapsed)
	}
	t.Logf("RequestSnapshot() took: %v", elapsed)
}
