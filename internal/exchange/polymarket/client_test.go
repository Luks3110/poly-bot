package polymarket

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/frn-lucas/poly-bot/internal/domain"
	"github.com/frn-lucas/poly-bot/internal/exchange"
)

func TestNewClient(t *testing.T) {
	client, err := NewClient("https://polygon-rpc.com", "0xprivatekey")
	if err != nil {
		t.Fatalf("NewClient error = %v", err)
	}
	if client == nil {
		t.Fatal("NewClient returned nil")
	}
	if client.rpcURL != "https://polygon-rpc.com" {
		t.Errorf("rpcURL = %q, want %q", client.rpcURL, "https://polygon-rpc.com")
	}
	if client.privateKey != "0xprivatekey" {
		t.Errorf("privateKey not set correctly")
	}
}

func TestClient_Name(t *testing.T) {
	client, err := NewClient("", "")
	if err != nil {
		t.Fatalf("NewClient error = %v", err)
	}
	if name := client.Name(); name != domain.ExchangePolymarket {
		t.Errorf("Name() = %q, want %q", name, domain.ExchangePolymarket)
	}
}

func TestClient_ImplementsExchange(t *testing.T) {
	// Compile-time check is in client.go, but let's verify at runtime too
	var _ exchange.Exchange = (*Client)(nil)

	client, err := NewClient("https://polygon-rpc.com", "key")
	if err != nil {
		t.Fatalf("NewClient error = %v", err)
	}
	var ex exchange.Exchange = client
	if ex.Name() != domain.ExchangePolymarket {
		t.Errorf("Interface Name() = %q, want %q", ex.Name(), domain.ExchangePolymarket)
	}
}

func TestClient_Subscribe_EmptyMarkets(t *testing.T) {
	client, err := NewClient("", "")
	if err != nil {
		t.Fatalf("NewClient error = %v", err)
	}
	ctx := context.Background()
	tickChan := make(chan domain.MarketTick, 10)

	err = client.Subscribe(ctx, []string{}, tickChan)
	if err == nil {
		t.Error("Subscribe with empty markets should return error")
	}
}

func TestClient_Subscribe_EmitsTicks(t *testing.T) {
	// Skip this test in CI/CD environments - requires real CLOB WebSocket endpoint
	// This is an integration test, not a unit test
	t.Skip("Skipping integration test - requires live CLOB WebSocket endpoint")

	client, err := NewClient("", "")
	if err != nil {
		t.Fatalf("NewClient error = %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tickChan := make(chan domain.MarketTick, 100)
	markets := []string{"market-1"}

	// Run subscribe in goroutine
	errChan := make(chan error, 1)
	go func() {
		errChan <- client.Subscribe(ctx, markets, tickChan)
	}()

	// Wait for ticks
	var ticks []domain.MarketTick
	timeout := time.After(1500 * time.Millisecond)

collectLoop:
	for {
		select {
		case tick := <-tickChan:
			ticks = append(ticks, tick)
			// We expect at least 2 ticks (YES and NO) per second
			if len(ticks) >= 2 {
				break collectLoop
			}
		case <-timeout:
			break collectLoop
		}
	}

	// Cancel context to stop subscription
	cancel()

	// Check we received ticks
	if len(ticks) < 2 {
		t.Errorf("Expected at least 2 ticks, got %d", len(ticks))
	}

	// Verify tick properties
	for _, tick := range ticks {
		if tick.Exchange != domain.ExchangePolymarket {
			t.Errorf("Tick exchange = %q, want %q", tick.Exchange, domain.ExchangePolymarket)
		}
		if tick.EventID != "market-1" {
			t.Errorf("Tick EventID = %q, want %q", tick.EventID, "market-1")
		}
		if tick.Outcome != domain.OutcomeYes && tick.Outcome != domain.OutcomeNo {
			t.Errorf("Tick Outcome = %q, want YES or NO", tick.Outcome)
		}
		if tick.BidPrice <= 0 {
			t.Errorf("Tick BidPrice = %v, want > 0", tick.BidPrice)
		}
		if tick.AskPrice <= 0 {
			t.Errorf("Tick AskPrice = %v, want > 0", tick.AskPrice)
		}
	}

	// Wait for subscribe to return
	select {
	case err := <-errChan:
		if err != context.Canceled && err != context.DeadlineExceeded {
			t.Errorf("Subscribe error = %v, want context error", err)
		}
	case <-time.After(time.Second):
		t.Error("Subscribe did not return after context cancel")
	}
}

func TestClient_PlaceOrder_Valid(t *testing.T) {
	// Skip this test in CI/CD environments - requires real CLOB API endpoint
	// This is an integration test, not a unit test
	t.Skip("Skipping integration test - requires live CLOB API endpoint")

	client, err := NewClient("", "")
	if err != nil {
		t.Fatalf("NewClient error = %v", err)
	}
	ctx := context.Background()

	order := exchange.OrderRequest{
		MarketID: "market-123",
		Outcome:  domain.OutcomeYes,
		Side:     domain.OrderSideBuy,
		Price:    0.55,
		Size:     100,
	}

	result, err := client.PlaceOrder(ctx, order)
	if err != nil {
		t.Fatalf("PlaceOrder error = %v", err)
	}

	// Verify stub response
	if result.OrderID == "" {
		t.Error("OrderID should not be empty")
	}
	if result.Venue != domain.ExchangePolymarket {
		t.Errorf("Venue = %q, want %q", result.Venue, domain.ExchangePolymarket)
	}
	if result.Side != domain.OrderSideBuy {
		t.Errorf("Side = %q, want %q", result.Side, domain.OrderSideBuy)
	}
	if result.RequestedPrice != 0.55 {
		t.Errorf("RequestedPrice = %v, want %v", result.RequestedPrice, 0.55)
	}
	if result.RequestedSize != 100 {
		t.Errorf("RequestedSize = %v, want %v", result.RequestedSize, 100.0)
	}
	if result.Status != domain.OrderStatusFilled {
		t.Errorf("Status = %q, want %q", result.Status, domain.OrderStatusFilled)
	}
	if result.FilledSize != result.RequestedSize {
		t.Errorf("FilledSize = %v, want %v", result.FilledSize, result.RequestedSize)
	}
}

func TestClient_PlaceOrder_Invalid(t *testing.T) {
	client, err := NewClient("", "")
	if err != nil {
		t.Fatalf("NewClient error = %v", err)
	}
	ctx := context.Background()

	order := exchange.OrderRequest{
		// Missing required fields
	}

	_, err = client.PlaceOrder(ctx, order)
	if err == nil {
		t.Error("PlaceOrder with invalid order should return error")
	}
}

func TestClient_GetBalance(t *testing.T) {
	client, err := NewClient("", "")
	if err != nil {
		t.Fatalf("NewClient error = %v", err)
	}
	ctx := context.Background()

	balance, err := client.GetBalance(ctx)
	if err != nil {
		t.Fatalf("GetBalance error = %v", err)
	}

	// Verify stub response
	if balance.Currency != "USDC" {
		t.Errorf("Currency = %q, want %q", balance.Currency, "USDC")
	}
	if balance.Available <= 0 {
		t.Errorf("Available = %v, want > 0", balance.Available)
	}
	if balance.Total < balance.Available {
		t.Errorf("Total (%v) should be >= Available (%v)", balance.Total, balance.Available)
	}
}

// TestEmitTick verifies non-blocking writes to tickChan.
func TestEmitTick(t *testing.T) {
	client, err := NewClient("https://polygon-rpc.com", "0xprivatekey")
	if err != nil {
		t.Fatalf("NewClient error = %v", err)
	}

	// Test with buffered channel (enough capacity)
	tickChan := make(chan domain.MarketTick, 100)
	tick := domain.MarketTick{
		EventID:   "market-1",
		Outcome:   domain.OutcomeYes,
		BidPrice:  0.60,
		BidSize:   100,
		AskPrice:  0.65,
		AskSize:   50,
		Exchange:  domain.ExchangePolymarket,
		Timestamp: time.Now(),
	}

	client.EmitTick(tickChan, tick)

	// Verify tick received
	select {
	case received := <-tickChan:
		if received.EventID != "market-1" {
			t.Errorf("EventID = %q, want market-1", received.EventID)
		}
		if received.BidPrice != 0.60 {
			t.Errorf("BidPrice = %v, want 0.60", received.BidPrice)
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("Tick not received on channel")
	}

	// Test with full channel (simulate drops)
	fullChan := make(chan domain.MarketTick, 1)
	fullChan <- domain.MarketTick{} // Fill channel

	initialDropped := client.droppedTicks.Load()
	client.EmitTick(fullChan, tick)
	finalDropped := client.droppedTicks.Load()

	// Verify dropped ticks incremented
	if finalDropped <= initialDropped {
		t.Errorf("droppedTicks = %d, want > %d", finalDropped, initialDropped)
	}
}

// TestSpreadCalculation verifies spread percentage calculation.
func TestSpreadCalculation(t *testing.T) {
	client, err := NewClient("", "")
	if err != nil {
		t.Fatalf("NewClient error = %v", err)
	}

	// Test normal spread
	spread := client.CalculateSpreadPercent(0.60, 0.65)
	expected := 8.333333333333332 // ((0.65 - 0.60) / 0.60) * 100
	// Use approximate comparison for floating point
	if spread < expected-0.0001 || spread > expected+0.0001 {
		t.Errorf("Spread = %v, want %v", spread, expected)
	}

	// Test zero bid
	spread = client.CalculateSpreadPercent(0, 0.65)
	if spread != 0 {
		t.Errorf("Spread with zero bid = %v, want 0", spread)
	}

	// Test zero ask
	spread = client.CalculateSpreadPercent(0.60, 0)
	if spread != 0 {
		t.Errorf("Spread with zero ask = %v, want 0", spread)
	}

	// Test negative values
	spread = client.CalculateSpreadPercent(-0.60, 0.65)
	if spread != 0 {
		t.Errorf("Spread with negative bid = %v, want 0", spread)
	}
}

// TestDroppedTickLogging verifies dropped tick logging frequency.
func TestDroppedTickLogging(t *testing.T) {
	client, err := NewClient("", "")
	if err != nil {
		t.Fatalf("NewClient error = %v", err)
	}

	// Create unbuffered channel to force drops
	tickChan := make(chan domain.MarketTick, 0)
	tick := domain.MarketTick{EventID: "market-1", Outcome: domain.OutcomeYes, Exchange: domain.ExchangePolymarket}

	// Drop 50 ticks
	for i := 0; i < 50; i++ {
		client.EmitTick(tickChan, tick)
	}

	dropped := client.droppedTicks.Load()
	if dropped != 50 {
		t.Errorf("droppedTicks = %d, want 50", dropped)
	}

	// Drop 50 more (total 100) - should trigger log
	for i := 0; i < 50; i++ {
		client.EmitTick(tickChan, tick)
	}

	dropped = client.droppedTicks.Load()
	if dropped != 100 {
		t.Errorf("droppedTicks = %d, want 100", dropped)
	}

	// Note: Log output not verified in unit test (would require log capture)
}

// TestMarketTickFields verifies MarketTick structure.
func TestMarketTickFields(t *testing.T) {
	client, err := NewClient("", "")
	if err != nil {
		t.Fatalf("NewClient error = %v", err)
	}

	// Create orderbook with bid and ask
	marketID := "market-1"
	ob := client.orderbookManager.GetOrCreateOrderbook(marketID)

	snapshot := OrderbookSnapshotData{
		Bids: []OrderBookLevel{{Price: 0.60, Size: 100}},
		Asks: []OrderBookLevel{{Price: 0.65, Size: 50}},
	}
	if err := ob.ApplySnapshot(snapshot); err != nil {
		t.Fatalf("ApplySnapshot error = %v", err)
	}

	// Create tick from orderbook
	bestBid := ob.GetBestBid()
	bestAsk := ob.GetBestAsk()

	if bestBid == nil {
		t.Fatal("BestBid is nil")
	}
	if bestAsk == nil {
		t.Fatal("BestAsk is nil")
	}

	tickChan := make(chan domain.MarketTick, 1)
	tick := domain.MarketTick{
		EventID:   marketID,
		Outcome:   domain.OutcomeYes,
		BidPrice:  bestBid.Price,
		BidSize:   bestBid.Size,
		AskPrice:  bestAsk.Price,
		AskSize:   bestAsk.Size,
		Exchange:  domain.ExchangePolymarket,
		Timestamp: time.Now(),
	}

	client.EmitTick(tickChan, tick)

	// Verify tick fields
	received := <-tickChan
	if received.EventID != marketID {
		t.Errorf("EventID = %q, want %q", received.EventID, marketID)
	}
	if received.BidPrice != 0.60 {
		t.Errorf("BidPrice = %v, want 0.60", received.BidPrice)
	}
	if received.AskPrice != 0.65 {
		t.Errorf("AskPrice = %v, want 0.65", received.AskPrice)
	}
	if received.BidSize != 100 {
		t.Errorf("BidSize = %v, want 100", received.BidSize)
	}
	if received.AskSize != 50 {
		t.Errorf("AskSize = %v, want 50", received.AskSize)
	}
	if received.Exchange != domain.ExchangePolymarket {
		t.Errorf("Exchange = %q, want polymarket", received.Exchange)
	}
	if time.Since(received.Timestamp) > 100*time.Millisecond {
		t.Error("Timestamp is too old")
	}
}

// TestHandleOrderbookMessage verifies orderbook message handling.
func TestHandleOrderbookMessage(t *testing.T) {
	client, err := NewClient("", "")
	if err != nil {
		t.Fatalf("NewClient error = %v", err)
	}

	tickChan := make(chan domain.MarketTick, 10)
	marketID := "market-1"

	// Create snapshot message
	snapshotMsg := WSMessage{
		Type:     "snapshot",
		MarketID: marketID,
		Data:     nil,
	}
	snapshotData := OrderbookSnapshotData{
		Bids: []OrderBookLevel{{Price: 0.60, Size: 100}},
		Asks: []OrderBookLevel{{Price: 0.65, Size: 50}},
	}
	snapshotMsg.Data, _ = json.Marshal(snapshotData)

	// Handle snapshot
	if err := client.handleOrderbookMessage(&snapshotMsg, tickChan); err != nil {
		t.Errorf("handleOrderbookMessage error = %v", err)
	}

	// Verify tick emitted
	select {
	case tick := <-tickChan:
		if tick.EventID != marketID {
			t.Errorf("Tick EventID = %q, want %q", tick.EventID, marketID)
		}
		if tick.BidPrice != 0.60 {
			t.Errorf("BidPrice = %v, want 0.60", tick.BidPrice)
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("No tick emitted after snapshot")
	}

	// Create update message
	updateMsg := WSMessage{
		Type:     "orderbook_update",
		MarketID: marketID,
		Data:     nil,
	}
	updateData := OrderbookUpdateData{
		Side:     "buy",
		Price:    0.61,
		Size:     150,
		Sequence: 1,
	}
	updateMsg.Data, _ = json.Marshal(updateData)

	// Handle update
	if err := client.handleOrderbookMessage(&updateMsg, tickChan); err != nil {
		t.Errorf("handleOrderbookMessage error = %v", err)
	}

	// Verify tick emitted with updated bid
	select {
	case tick := <-tickChan:
		if tick.BidPrice != 0.61 {
			t.Errorf("BidPrice = %v, want 0.61 after update", tick.BidPrice)
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("No tick emitted after update")
	}
}

// TestNewClientWithOrderbookManager verifies OrderbookManager initialization.
func TestNewClientWithOrderbookManager(t *testing.T) {
	client, err := NewClient("https://polygon-rpc.com", "0xprivatekey")
	if err != nil {
		t.Fatalf("NewClient error = %v", err)
	}

	if client.orderbookManager == nil {
		t.Error("orderbookManager is nil")
	}
	if client.droppedTicks.Load() != 0 {
		t.Errorf("droppedTicks = %d, want 0", client.droppedTicks.Load())
	}
}
