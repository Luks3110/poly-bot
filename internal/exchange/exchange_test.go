package exchange

import (
	"testing"

	"github.com/frn-lucas/poly-bot/internal/domain"
)

func TestOrderRequest_Validate(t *testing.T) {
	tests := []struct {
		name    string
		order   OrderRequest
		wantErr bool
	}{
		{
			name:    "empty order",
			order:   OrderRequest{},
			wantErr: true,
		},
		{
			name: "missing market_id",
			order: OrderRequest{
				Outcome: domain.OutcomeYes,
				Side:    domain.OrderSideBuy,
				Price:   0.50,
				Size:    100,
			},
			wantErr: true,
		},
		{
			name: "invalid outcome",
			order: OrderRequest{
				MarketID: "market-1",
				Outcome:  "MAYBE",
				Side:     domain.OrderSideBuy,
				Price:    0.50,
				Size:     100,
			},
			wantErr: true,
		},
		{
			name: "invalid side",
			order: OrderRequest{
				MarketID: "market-1",
				Outcome:  domain.OutcomeYes,
				Side:     "HOLD",
				Price:    0.50,
				Size:     100,
			},
			wantErr: true,
		},
		{
			name: "price too low",
			order: OrderRequest{
				MarketID: "market-1",
				Outcome:  domain.OutcomeYes,
				Side:     domain.OrderSideBuy,
				Price:    0,
				Size:     100,
			},
			wantErr: true,
		},
		{
			name: "price too high",
			order: OrderRequest{
				MarketID: "market-1",
				Outcome:  domain.OutcomeYes,
				Side:     domain.OrderSideBuy,
				Price:    1.0,
				Size:     100,
			},
			wantErr: true,
		},
		{
			name: "negative size",
			order: OrderRequest{
				MarketID: "market-1",
				Outcome:  domain.OutcomeYes,
				Side:     domain.OrderSideBuy,
				Price:    0.50,
				Size:     -10,
			},
			wantErr: true,
		},
		{
			name: "zero size",
			order: OrderRequest{
				MarketID: "market-1",
				Outcome:  domain.OutcomeYes,
				Side:     domain.OrderSideBuy,
				Price:    0.50,
				Size:     0,
			},
			wantErr: true,
		},
		{
			name: "valid buy YES",
			order: OrderRequest{
				MarketID: "market-1",
				Outcome:  domain.OutcomeYes,
				Side:     domain.OrderSideBuy,
				Price:    0.50,
				Size:     100,
			},
			wantErr: false,
		},
		{
			name: "valid sell NO",
			order: OrderRequest{
				MarketID: "market-1",
				Outcome:  domain.OutcomeNo,
				Side:     domain.OrderSideSell,
				Price:    0.45,
				Size:     50,
			},
			wantErr: false,
		},
		{
			name: "valid extreme low price",
			order: OrderRequest{
				MarketID: "market-1",
				Outcome:  domain.OutcomeYes,
				Side:     domain.OrderSideBuy,
				Price:    0.01,
				Size:     100,
			},
			wantErr: false,
		},
		{
			name: "valid extreme high price",
			order: OrderRequest{
				MarketID: "market-1",
				Outcome:  domain.OutcomeYes,
				Side:     domain.OrderSideBuy,
				Price:    0.99,
				Size:     100,
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.order.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestOrderRequest_String(t *testing.T) {
	order := OrderRequest{
		MarketID: "market-123",
		Outcome:  domain.OutcomeYes,
		Side:     domain.OrderSideBuy,
		Price:    0.55,
		Size:     100,
	}

	s := order.String()
	if s == "" {
		t.Error("String() should not return empty string")
	}

	// Should contain key info
	if !containsSubstring(s, "buy") {
		t.Errorf("String() should contain side, got %q", s)
	}
	if !containsSubstring(s, "YES") {
		t.Errorf("String() should contain outcome, got %q", s)
	}
}

func TestBalance_String(t *testing.T) {
	balance := Balance{
		Available: 1000.50,
		Locked:    250.25,
		Total:     1250.75,
		Currency:  "USDC",
	}

	s := balance.String()
	if s == "" {
		t.Error("String() should not return empty string")
	}

	if !containsSubstring(s, "USDC") {
		t.Errorf("String() should contain currency, got %q", s)
	}
}

func TestErrors(t *testing.T) {
	// Verify error variables are initialized and distinct
	errors := []error{
		ErrNotConnected,
		ErrInvalidCredentials,
		ErrInsufficientBalance,
		ErrOrderRejected,
		ErrMarketNotFound,
		ErrRateLimited,
		ErrTimeout,
	}

	// Check all errors are non-nil
	for i, err := range errors {
		if err == nil {
			t.Errorf("Error at index %d is nil", i)
		}
	}

	// Check all errors have distinct messages
	messages := make(map[string]bool)
	for _, err := range errors {
		msg := err.Error()
		if messages[msg] {
			t.Errorf("Duplicate error message: %q", msg)
		}
		messages[msg] = true
	}
}

// Helper function
func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
