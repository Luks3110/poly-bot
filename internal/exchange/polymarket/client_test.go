package polymarket

import (
	"context"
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
