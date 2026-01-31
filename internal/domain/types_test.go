package domain

import (
	"encoding/json"
	"testing"
	"time"
)

func TestMarketTick_JSONRoundTrip(t *testing.T) {
	tick := MarketTick{
		EventID:   "event-123",
		Outcome:   OutcomeYes,
		BidPrice:  0.55,
		AskPrice:  0.57,
		BidSize:   1000.0,
		AskSize:   500.0,
		Exchange:  ExchangePolymarket,
		Timestamp: time.Date(2025, 1, 30, 12, 0, 0, 0, time.UTC),
	}

	data, err := json.Marshal(tick)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var decoded MarketTick
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if decoded.EventID != tick.EventID {
		t.Errorf("EventID mismatch: got %q, want %q", decoded.EventID, tick.EventID)
	}
	if decoded.Outcome != tick.Outcome {
		t.Errorf("Outcome mismatch: got %q, want %q", decoded.Outcome, tick.Outcome)
	}
	if decoded.BidPrice != tick.BidPrice {
		t.Errorf("BidPrice mismatch: got %v, want %v", decoded.BidPrice, tick.BidPrice)
	}
	if decoded.AskPrice != tick.AskPrice {
		t.Errorf("AskPrice mismatch: got %v, want %v", decoded.AskPrice, tick.AskPrice)
	}
	if decoded.Exchange != tick.Exchange {
		t.Errorf("Exchange mismatch: got %q, want %q", decoded.Exchange, tick.Exchange)
	}
	if !decoded.Timestamp.Equal(tick.Timestamp) {
		t.Errorf("Timestamp mismatch: got %v, want %v", decoded.Timestamp, tick.Timestamp)
	}
}

func TestMarketTick_JSONFieldNames(t *testing.T) {
	tick := MarketTick{
		EventID:  "test",
		BidPrice: 0.5,
		AskPrice: 0.6,
	}

	data, _ := json.Marshal(tick)
	jsonStr := string(data)

	expectedFields := []string{
		`"event_id"`,
		`"outcome"`,
		`"bid_price"`,
		`"ask_price"`,
		`"bid_size"`,
		`"ask_size"`,
		`"exchange"`,
		`"timestamp"`,
	}

	for _, field := range expectedFields {
		if !contains(jsonStr, field) {
			t.Errorf("Expected JSON field %s not found in: %s", field, jsonStr)
		}
	}
}

func TestMarketTick_ZeroValue(t *testing.T) {
	var tick MarketTick

	// Zero value should marshal without error
	data, err := json.Marshal(tick)
	if err != nil {
		t.Fatalf("Marshal of zero value failed: %v", err)
	}

	// Zero value should not be considered valid
	if tick.IsValid() {
		t.Error("Zero value tick should not be valid")
	}

	// Zero value should have zero spread
	if tick.Spread() != 0 {
		t.Errorf("Zero value tick spread should be 0, got %v", tick.Spread())
	}

	// Should unmarshal back
	var decoded MarketTick
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal of zero value failed: %v", err)
	}
}

func TestMarketTick_IsValid(t *testing.T) {
	tests := []struct {
		name  string
		tick  MarketTick
		valid bool
	}{
		{
			name:  "zero value",
			tick:  MarketTick{},
			valid: false,
		},
		{
			name: "missing exchange",
			tick: MarketTick{
				EventID: "test",
				Outcome: OutcomeYes,
			},
			valid: false,
		},
		{
			name: "invalid outcome",
			tick: MarketTick{
				EventID:  "test",
				Outcome:  "MAYBE",
				Exchange: ExchangeKalshi,
			},
			valid: false,
		},
		{
			name: "valid YES",
			tick: MarketTick{
				EventID:  "test",
				Outcome:  OutcomeYes,
				Exchange: ExchangePolymarket,
			},
			valid: true,
		},
		{
			name: "valid NO",
			tick: MarketTick{
				EventID:  "test",
				Outcome:  OutcomeNo,
				Exchange: ExchangeKalshi,
			},
			valid: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.tick.IsValid(); got != tt.valid {
				t.Errorf("IsValid() = %v, want %v", got, tt.valid)
			}
		})
	}
}

func TestMarketTick_Spread(t *testing.T) {
	tests := []struct {
		name     string
		tick     MarketTick
		expected float64
	}{
		{
			name:     "zero prices",
			tick:     MarketTick{},
			expected: 0,
		},
		{
			name:     "only bid",
			tick:     MarketTick{BidPrice: 0.5},
			expected: 0,
		},
		{
			name: "normal spread",
			tick: MarketTick{
				BidPrice: 0.50,
				AskPrice: 0.52,
			},
			expected: 0.02,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.tick.Spread()
			if !floatEquals(got, tt.expected) {
				t.Errorf("Spread() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestMarketPair_JSONRoundTrip(t *testing.T) {
	pair := MarketPair{
		PolymarketID: "0x1234abcd",
		KalshiTicker: "PRES-2024-TRUMP",
		Label:        "Trump wins 2024",
	}

	data, err := json.Marshal(pair)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var decoded MarketPair
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if decoded != pair {
		t.Errorf("Round trip mismatch: got %+v, want %+v", decoded, pair)
	}
}

func TestMarketPair_ZeroValue(t *testing.T) {
	var pair MarketPair

	if pair.IsValid() {
		t.Error("Zero value pair should not be valid")
	}

	// String() should not panic on zero value
	s := pair.String()
	if s == "" {
		t.Error("String() on zero value should return something")
	}
}

func TestOpportunity_JSONRoundTrip(t *testing.T) {
	pair := &MarketPair{
		PolymarketID: "0xabc",
		KalshiTicker: "TEST-123",
		Label:        "Test Event",
	}

	opp := Opportunity{
		ID:         "opp-001",
		Type:       OpportunityTypeCrossVenue,
		Pair:       pair,
		BuyVenue:   ExchangePolymarket,
		BuyPrice:   0.45,
		SellVenue:  ExchangeKalshi,
		SellPrice:  0.50,
		Spread:     0.05,
		MaxSize:    500.0,
		DetectedAt: time.Date(2025, 1, 30, 14, 30, 0, 0, time.UTC),
	}

	data, err := json.Marshal(opp)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var decoded Opportunity
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if decoded.ID != opp.ID {
		t.Errorf("ID mismatch: got %q, want %q", decoded.ID, opp.ID)
	}
	if decoded.Type != opp.Type {
		t.Errorf("Type mismatch: got %q, want %q", decoded.Type, opp.Type)
	}
	if decoded.BuyPrice != opp.BuyPrice {
		t.Errorf("BuyPrice mismatch: got %v, want %v", decoded.BuyPrice, opp.BuyPrice)
	}
	if decoded.Pair == nil || *decoded.Pair != *opp.Pair {
		t.Errorf("Pair mismatch: got %+v, want %+v", decoded.Pair, opp.Pair)
	}
}

func TestOpportunity_NilPair(t *testing.T) {
	opp := Opportunity{
		ID:        "opp-nil-pair",
		Type:      OpportunityTypeDutchBook,
		Pair:      nil,
		BuyVenue:  ExchangePolymarket,
		SellVenue: ExchangePolymarket,
	}

	data, err := json.Marshal(opp)
	if err != nil {
		t.Fatalf("Marshal with nil pair failed: %v", err)
	}

	// pair should be omitted (omitempty)
	if contains(string(data), `"pair":null`) {
		t.Error("nil pair should be omitted with omitempty")
	}

	var decoded Opportunity
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if decoded.Pair != nil {
		t.Errorf("Expected nil pair after decode, got %+v", decoded.Pair)
	}
}

func TestOpportunity_IsActionable(t *testing.T) {
	tests := []struct {
		name       string
		opp        Opportunity
		actionable bool
	}{
		{
			name:       "zero value",
			opp:        Opportunity{},
			actionable: false,
		},
		{
			name: "zero spread",
			opp: Opportunity{
				BuyVenue:  ExchangePolymarket,
				SellVenue: ExchangeKalshi,
				MaxSize:   100,
			},
			actionable: false,
		},
		{
			name: "zero size",
			opp: Opportunity{
				BuyVenue:  ExchangePolymarket,
				SellVenue: ExchangeKalshi,
				Spread:    0.05,
			},
			actionable: false,
		},
		{
			name: "actionable",
			opp: Opportunity{
				BuyVenue:  ExchangePolymarket,
				SellVenue: ExchangeKalshi,
				Spread:    0.05,
				MaxSize:   100,
			},
			actionable: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.opp.IsActionable(); got != tt.actionable {
				t.Errorf("IsActionable() = %v, want %v", got, tt.actionable)
			}
		})
	}
}

func TestOpportunity_SpreadPercent(t *testing.T) {
	tests := []struct {
		name     string
		opp      Opportunity
		expected float64
	}{
		{
			name:     "zero buy price",
			opp:      Opportunity{BuyPrice: 0, Spread: 0.05},
			expected: 0,
		},
		{
			name:     "10% spread",
			opp:      Opportunity{BuyPrice: 0.50, Spread: 0.05},
			expected: 10.0,
		},
		{
			name:     "5% spread",
			opp:      Opportunity{BuyPrice: 0.40, Spread: 0.02},
			expected: 5.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.opp.SpreadPercent()
			if !floatEquals(got, tt.expected) {
				t.Errorf("SpreadPercent() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestOrderResult_JSONRoundTrip(t *testing.T) {
	submitted := time.Date(2025, 1, 30, 15, 0, 0, 0, time.UTC)
	completed := time.Date(2025, 1, 30, 15, 0, 1, 0, time.UTC)

	order := OrderResult{
		OrderID:        "order-xyz-123",
		Venue:          ExchangeKalshi,
		Side:           OrderSideBuy,
		RequestedPrice: 0.50,
		RequestedSize:  100.0,
		FilledPrice:    0.51,
		FilledSize:     100.0,
		Status:         OrderStatusFilled,
		Error:          "",
		SubmittedAt:    submitted,
		CompletedAt:    completed,
	}

	data, err := json.Marshal(order)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var decoded OrderResult
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if decoded.OrderID != order.OrderID {
		t.Errorf("OrderID mismatch: got %q, want %q", decoded.OrderID, order.OrderID)
	}
	if decoded.Status != order.Status {
		t.Errorf("Status mismatch: got %q, want %q", decoded.Status, order.Status)
	}
	if decoded.FilledPrice != order.FilledPrice {
		t.Errorf("FilledPrice mismatch: got %v, want %v", decoded.FilledPrice, order.FilledPrice)
	}
}

func TestOrderResult_ZeroValue(t *testing.T) {
	var order OrderResult

	// Zero value should marshal
	_, err := json.Marshal(order)
	if err != nil {
		t.Fatalf("Marshal of zero value failed: %v", err)
	}

	if order.IsFilled() {
		t.Error("Zero value should not be filled")
	}
	if order.IsComplete() {
		t.Error("Zero value should not be complete")
	}
}

func TestOrderResult_FillRatio(t *testing.T) {
	tests := []struct {
		name     string
		order    OrderResult
		expected float64
	}{
		{
			name:     "zero requested",
			order:    OrderResult{RequestedSize: 0, FilledSize: 100},
			expected: 0,
		},
		{
			name:     "fully filled",
			order:    OrderResult{RequestedSize: 100, FilledSize: 100},
			expected: 1.0,
		},
		{
			name:     "half filled",
			order:    OrderResult{RequestedSize: 100, FilledSize: 50},
			expected: 0.5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.order.FillRatio()
			if !floatEquals(got, tt.expected) {
				t.Errorf("FillRatio() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestOrderResult_Slippage(t *testing.T) {
	tests := []struct {
		name     string
		order    OrderResult
		expected float64
	}{
		{
			name: "buy with positive slippage (bad)",
			order: OrderResult{
				Side:           OrderSideBuy,
				RequestedPrice: 0.50,
				FilledPrice:    0.52,
			},
			expected: 0.02,
		},
		{
			name: "buy with negative slippage (good)",
			order: OrderResult{
				Side:           OrderSideBuy,
				RequestedPrice: 0.50,
				FilledPrice:    0.48,
			},
			expected: -0.02,
		},
		{
			name: "sell with positive slippage (bad)",
			order: OrderResult{
				Side:           OrderSideSell,
				RequestedPrice: 0.50,
				FilledPrice:    0.48,
			},
			expected: 0.02,
		},
		{
			name: "sell with negative slippage (good)",
			order: OrderResult{
				Side:           OrderSideSell,
				RequestedPrice: 0.50,
				FilledPrice:    0.52,
			},
			expected: -0.02,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.order.Slippage()
			if !floatEquals(got, tt.expected) {
				t.Errorf("Slippage() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestExecution_JSONRoundTrip(t *testing.T) {
	exec := Execution{
		ID:            "exec-001",
		OpportunityID: "opp-001",
		Orders: []OrderResult{
			{
				OrderID:        "order-1",
				Venue:          ExchangePolymarket,
				Side:           OrderSideBuy,
				RequestedPrice: 0.45,
				RequestedSize:  100,
				FilledPrice:    0.45,
				FilledSize:     100,
				Status:         OrderStatusFilled,
				SubmittedAt:    time.Now().UTC(),
				CompletedAt:    time.Now().UTC(),
			},
			{
				OrderID:        "order-2",
				Venue:          ExchangeKalshi,
				Side:           OrderSideSell,
				RequestedPrice: 0.50,
				RequestedSize:  100,
				FilledPrice:    0.50,
				FilledSize:     100,
				Status:         OrderStatusFilled,
				SubmittedAt:    time.Now().UTC(),
				CompletedAt:    time.Now().UTC(),
			},
		},
		NetPnL:    5.0,
		Status:    ExecutionStatusSuccess,
		Timestamp: time.Date(2025, 1, 30, 16, 0, 0, 0, time.UTC),
	}

	data, err := json.Marshal(exec)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var decoded Execution
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if decoded.ID != exec.ID {
		t.Errorf("ID mismatch: got %q, want %q", decoded.ID, exec.ID)
	}
	if len(decoded.Orders) != len(exec.Orders) {
		t.Errorf("Orders length mismatch: got %d, want %d", len(decoded.Orders), len(exec.Orders))
	}
	if decoded.NetPnL != exec.NetPnL {
		t.Errorf("NetPnL mismatch: got %v, want %v", decoded.NetPnL, exec.NetPnL)
	}
}

func TestExecution_ZeroValue(t *testing.T) {
	var exec Execution

	// Zero value should marshal
	data, err := json.Marshal(exec)
	if err != nil {
		t.Fatalf("Marshal of zero value failed: %v", err)
	}

	if exec.IsSuccess() {
		t.Error("Zero value should not be success")
	}
	if exec.IsPartial() {
		t.Error("Zero value should not be partial")
	}

	// Should have empty orders slice in JSON
	var decoded Execution
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	// Orders will be null in JSON, decoded as nil slice
	if decoded.Orders != nil && len(decoded.Orders) > 0 {
		t.Error("Zero value should have nil/empty orders")
	}
}

func TestExecution_TotalFilledSize(t *testing.T) {
	tests := []struct {
		name     string
		exec     Execution
		expected float64
	}{
		{
			name:     "no orders",
			exec:     Execution{},
			expected: 0,
		},
		{
			name: "single order",
			exec: Execution{
				Orders: []OrderResult{{FilledSize: 100}},
			},
			expected: 100,
		},
		{
			name: "multiple orders",
			exec: Execution{
				Orders: []OrderResult{
					{FilledSize: 100},
					{FilledSize: 50},
					{FilledSize: 25},
				},
			},
			expected: 175,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.exec.TotalFilledSize()
			if !floatEquals(got, tt.expected) {
				t.Errorf("TotalFilledSize() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestExecution_FailedOrders(t *testing.T) {
	exec := Execution{
		Orders: []OrderResult{
			{OrderID: "1", Status: OrderStatusFilled},
			{OrderID: "2", Status: OrderStatusCancelled},
			{OrderID: "3", Status: OrderStatusRejected},
			{OrderID: "4", Status: OrderStatusPending},
		},
	}

	failed := exec.FailedOrders()
	if len(failed) != 2 {
		t.Errorf("Expected 2 failed orders, got %d", len(failed))
	}

	ids := make(map[string]bool)
	for _, o := range failed {
		ids[o.OrderID] = true
	}

	if !ids["2"] || !ids["3"] {
		t.Errorf("Wrong failed orders returned: %v", ids)
	}
}

func TestString_Methods(t *testing.T) {
	// Verify String() methods don't panic and return non-empty strings
	tick := MarketTick{EventID: "test", Outcome: OutcomeYes, Exchange: ExchangePolymarket}
	if s := tick.String(); s == "" {
		t.Error("MarketTick.String() should not be empty")
	}

	pair := MarketPair{Label: "Test"}
	if s := pair.String(); s != "Test" {
		t.Errorf("MarketPair.String() with label should return label, got %q", s)
	}

	pairNoLabel := MarketPair{PolymarketID: "poly", KalshiTicker: "kalshi"}
	if s := pairNoLabel.String(); s == "" {
		t.Error("MarketPair.String() without label should not be empty")
	}

	opp := Opportunity{Type: OpportunityTypeCrossVenue, BuyVenue: "a", SellVenue: "b"}
	if s := opp.String(); s == "" {
		t.Error("Opportunity.String() should not be empty")
	}

	order := OrderResult{OrderID: "test", Venue: ExchangeKalshi, Side: OrderSideBuy}
	if s := order.String(); s == "" {
		t.Error("OrderResult.String() should not be empty")
	}

	exec := Execution{ID: "test", Status: ExecutionStatusSuccess}
	if s := exec.String(); s == "" {
		t.Error("Execution.String() should not be empty")
	}
}

// Helper functions

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func floatEquals(a, b float64) bool {
	const epsilon = 1e-9
	diff := a - b
	if diff < 0 {
		diff = -diff
	}
	return diff < epsilon
}
