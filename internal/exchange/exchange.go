// Package exchange defines the interface for exchange clients.
// Exchange clients connect to prediction market venues (Polymarket, Kalshi)
// to subscribe to price feeds and execute orders.
package exchange

import (
	"context"
	"errors"
	"fmt"

	"github.com/frn-lucas/poly-bot/internal/domain"
)

// Common errors returned by exchange operations.
var (
	// ErrNotConnected indicates the exchange client is not connected.
	ErrNotConnected = errors.New("exchange: not connected")

	// ErrInvalidCredentials indicates authentication failed.
	ErrInvalidCredentials = errors.New("exchange: invalid credentials")

	// ErrInsufficientBalance indicates not enough funds to place order.
	ErrInsufficientBalance = errors.New("exchange: insufficient balance")

	// ErrOrderRejected indicates the exchange rejected the order.
	ErrOrderRejected = errors.New("exchange: order rejected")

	// ErrMarketNotFound indicates the requested market doesn't exist.
	ErrMarketNotFound = errors.New("exchange: market not found")

	// ErrRateLimited indicates the exchange rate limited the request.
	ErrRateLimited = errors.New("exchange: rate limited")

	// ErrTimeout indicates the operation timed out.
	ErrTimeout = errors.New("exchange: timeout")
)

// OrderRequest represents a request to place an order on an exchange.
type OrderRequest struct {
	// MarketID is the exchange-specific market identifier.
	MarketID string `json:"market_id"`

	// Outcome is the side of the market (YES or NO).
	Outcome string `json:"outcome"`

	// Side is whether this is a buy or sell order.
	Side string `json:"side"`

	// Price is the limit price (0-1 for prediction markets).
	Price float64 `json:"price"`

	// Size is the order size in contracts/shares.
	Size float64 `json:"size"`
}

// Validate checks if the order request has valid fields.
func (o OrderRequest) Validate() error {
	if o.MarketID == "" {
		return fmt.Errorf("order request: market_id is required")
	}
	if o.Outcome != domain.OutcomeYes && o.Outcome != domain.OutcomeNo {
		return fmt.Errorf("order request: outcome must be %q or %q", domain.OutcomeYes, domain.OutcomeNo)
	}
	if o.Side != domain.OrderSideBuy && o.Side != domain.OrderSideSell {
		return fmt.Errorf("order request: side must be %q or %q", domain.OrderSideBuy, domain.OrderSideSell)
	}
	if o.Price <= 0 || o.Price >= 1 {
		return fmt.Errorf("order request: price must be between 0 and 1 (exclusive)")
	}
	if o.Size <= 0 {
		return fmt.Errorf("order request: size must be positive")
	}
	return nil
}

// String returns a human-readable representation for debugging.
func (o OrderRequest) String() string {
	return fmt.Sprintf("%s %s %.2f@%.4f on %s/%s",
		o.Side, o.Outcome, o.Size, o.Price, o.MarketID, o.Outcome)
}

// Balance represents an account balance on an exchange.
type Balance struct {
	// Available is the amount available for trading.
	Available float64 `json:"available"`

	// Locked is the amount locked in open orders.
	Locked float64 `json:"locked"`

	// Total is Available + Locked.
	Total float64 `json:"total"`

	// Currency is the currency code (e.g., "USDC", "USD").
	Currency string `json:"currency"`
}

// String returns a human-readable representation for debugging.
func (b Balance) String() string {
	return fmt.Sprintf("%s: %.2f available, %.2f locked, %.2f total",
		b.Currency, b.Available, b.Locked, b.Total)
}

// Exchange defines the interface for exchange clients.
// Implementations connect to prediction market venues via WebSocket for
// price feeds and execute orders through their respective APIs.
type Exchange interface {
	// Subscribe connects to the exchange and starts streaming market data.
	// Market ticks are sent to tickChan for each subscribed market.
	// The method blocks until ctx is cancelled or an error occurs.
	// Markets is a slice of exchange-specific market identifiers.
	Subscribe(ctx context.Context, markets []string, tickChan chan<- domain.MarketTick) error

	// PlaceOrder submits an order to the exchange.
	// Returns the order result with fill information.
	PlaceOrder(ctx context.Context, order OrderRequest) (domain.OrderResult, error)

	// GetBalance retrieves the current account balance.
	GetBalance(ctx context.Context) (Balance, error)

	// Name returns the exchange identifier (e.g., "polymarket", "kalshi").
	Name() string
}
