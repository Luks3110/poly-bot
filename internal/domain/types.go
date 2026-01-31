// Package domain defines core types for the arbitrage engine.
// These types flow through channels between goroutines for market data processing,
// opportunity detection, and execution tracking.
package domain

import (
	"fmt"
	"time"
)

// Outcome constants for market positions.
const (
	OutcomeYes = "YES"
	OutcomeNo  = "NO"
)

// Exchange constants for venue identification.
const (
	ExchangePolymarket = "polymarket"
	ExchangeKalshi     = "kalshi"
)

// Opportunity type constants.
const (
	OpportunityTypeDutchBook  = "dutch_book"
	OpportunityTypeCrossVenue = "cross_venue"
)

// Execution status constants.
const (
	ExecutionStatusSuccess = "success"
	ExecutionStatusPartial = "partial"
	ExecutionStatusFailed  = "failed"
)

// Order status constants.
const (
	OrderStatusPending   = "pending"
	OrderStatusFilled    = "filled"
	OrderStatusPartial   = "partial"
	OrderStatusCancelled = "cancelled"
	OrderStatusRejected  = "rejected"
)

// Order side constants.
const (
	OrderSideBuy  = "buy"
	OrderSideSell = "sell"
)

// MarketTick represents a single price update from an exchange.
// Zero value is safe: empty strings and zero prices indicate no data.
type MarketTick struct {
	EventID   string    `json:"event_id"`
	Outcome   string    `json:"outcome"`    // "YES" or "NO"
	BidPrice  float64   `json:"bid_price"`  // Best bid price (0-1 for prediction markets)
	AskPrice  float64   `json:"ask_price"`  // Best ask price (0-1 for prediction markets)
	BidSize   float64   `json:"bid_size"`   // Size available at bid
	AskSize   float64   `json:"ask_size"`   // Size available at ask
	Exchange  string    `json:"exchange"`   // "polymarket" or "kalshi"
	Timestamp time.Time `json:"timestamp"`
}

// String returns a human-readable representation for debugging.
func (t MarketTick) String() string {
	return fmt.Sprintf("%s/%s@%s: bid=%.4f(%v) ask=%.4f(%v)",
		t.EventID, t.Outcome, t.Exchange,
		t.BidPrice, t.BidSize, t.AskPrice, t.AskSize)
}

// IsValid returns true if the tick has essential data populated.
func (t MarketTick) IsValid() bool {
	return t.EventID != "" && t.Exchange != "" && (t.Outcome == OutcomeYes || t.Outcome == OutcomeNo)
}

// Spread returns the bid-ask spread. Returns 0 if prices are invalid.
func (t MarketTick) Spread() float64 {
	if t.AskPrice <= 0 || t.BidPrice <= 0 {
		return 0
	}
	return t.AskPrice - t.BidPrice
}

// MarketPair maps equivalent events across Polymarket and Kalshi.
// Zero value is safe: empty strings indicate unconfigured pair.
type MarketPair struct {
	PolymarketID string `json:"polymarket_id"`
	KalshiTicker string `json:"kalshi_ticker"`
	Label        string `json:"label"`
}

// String returns a human-readable representation for debugging.
func (p MarketPair) String() string {
	if p.Label != "" {
		return p.Label
	}
	return fmt.Sprintf("poly:%s/kalshi:%s", p.PolymarketID, p.KalshiTicker)
}

// IsValid returns true if both exchange identifiers are set.
func (p MarketPair) IsValid() bool {
	return p.PolymarketID != "" && p.KalshiTicker != ""
}

// Opportunity represents a detected arbitrage opportunity.
// Zero value is safe: zero spread/size means no actionable opportunity.
type Opportunity struct {
	ID         string      `json:"id"`
	Type       string      `json:"type"` // "dutch_book" or "cross_venue"
	Pair       *MarketPair `json:"pair,omitempty"`
	BuyVenue   string      `json:"buy_venue"`
	BuyPrice   float64     `json:"buy_price"`
	SellVenue  string      `json:"sell_venue"`
	SellPrice  float64     `json:"sell_price"`
	Spread     float64     `json:"spread"`   // SellPrice - BuyPrice
	MaxSize    float64     `json:"max_size"` // Maximum executable size
	DetectedAt time.Time   `json:"detected_at"`
}

// String returns a human-readable representation for debugging.
func (o Opportunity) String() string {
	return fmt.Sprintf("%s: buy@%s(%.4f) sell@%s(%.4f) spread=%.4f size=%.2f",
		o.Type, o.BuyVenue, o.BuyPrice, o.SellVenue, o.SellPrice, o.Spread, o.MaxSize)
}

// IsActionable returns true if the opportunity can be executed.
func (o Opportunity) IsActionable() bool {
	return o.Spread > 0 && o.MaxSize > 0 && o.BuyVenue != "" && o.SellVenue != ""
}

// SpreadPercent returns the spread as a percentage of the buy price.
// Returns 0 if buy price is zero to avoid division by zero.
func (o Opportunity) SpreadPercent() float64 {
	if o.BuyPrice <= 0 {
		return 0
	}
	return (o.Spread / o.BuyPrice) * 100
}

// OrderResult represents the outcome of a single order execution.
// Zero value is safe: empty ID/status indicates no order was placed.
type OrderResult struct {
	OrderID     string    `json:"order_id"`
	Venue       string    `json:"venue"`       // "polymarket" or "kalshi"
	Side        string    `json:"side"`        // "buy" or "sell"
	RequestedPrice float64 `json:"requested_price"`
	RequestedSize  float64 `json:"requested_size"`
	FilledPrice float64   `json:"filled_price"` // Average fill price
	FilledSize  float64   `json:"filled_size"`  // Actual filled size
	Status      string    `json:"status"`       // "pending", "filled", "partial", "cancelled", "rejected"
	Error       string    `json:"error,omitempty"`
	SubmittedAt time.Time `json:"submitted_at"`
	CompletedAt time.Time `json:"completed_at,omitempty"`
}

// String returns a human-readable representation for debugging.
func (r OrderResult) String() string {
	return fmt.Sprintf("%s@%s: %s %.4f@%.4f -> filled %.4f@%.4f [%s]",
		r.OrderID, r.Venue, r.Side,
		r.RequestedSize, r.RequestedPrice,
		r.FilledSize, r.FilledPrice, r.Status)
}

// IsFilled returns true if the order was fully filled.
func (r OrderResult) IsFilled() bool {
	return r.Status == OrderStatusFilled
}

// IsComplete returns true if the order reached a terminal state.
func (r OrderResult) IsComplete() bool {
	return r.Status == OrderStatusFilled ||
		r.Status == OrderStatusCancelled ||
		r.Status == OrderStatusRejected
}

// FillRatio returns the ratio of filled size to requested size.
// Returns 0 if requested size is zero.
func (r OrderResult) FillRatio() float64 {
	if r.RequestedSize <= 0 {
		return 0
	}
	return r.FilledSize / r.RequestedSize
}

// Slippage returns the price slippage (positive means worse execution).
// For buys: filled > requested = positive slippage (bad)
// For sells: filled < requested = positive slippage (bad)
func (r OrderResult) Slippage() float64 {
	if r.Side == OrderSideBuy {
		return r.FilledPrice - r.RequestedPrice
	}
	return r.RequestedPrice - r.FilledPrice
}

// Execution represents the result of executing an arbitrage opportunity.
// Zero value is safe: empty status indicates no execution attempted.
type Execution struct {
	ID            string        `json:"id"`
	OpportunityID string        `json:"opportunity_id"`
	Orders        []OrderResult `json:"orders"`
	NetPnL        float64       `json:"net_pnl"`
	Status        string        `json:"status"` // "success", "partial", "failed"
	Error         string        `json:"error,omitempty"`
	Timestamp     time.Time     `json:"timestamp"`
}

// String returns a human-readable representation for debugging.
func (e Execution) String() string {
	return fmt.Sprintf("exec[%s] opp=%s status=%s pnl=%.4f orders=%d",
		e.ID, e.OpportunityID, e.Status, e.NetPnL, len(e.Orders))
}

// IsSuccess returns true if all orders executed successfully.
func (e Execution) IsSuccess() bool {
	return e.Status == ExecutionStatusSuccess
}

// IsPartial returns true if execution partially completed (unhedged position).
func (e Execution) IsPartial() bool {
	return e.Status == ExecutionStatusPartial
}

// TotalFilledSize returns the sum of all filled sizes across orders.
func (e Execution) TotalFilledSize() float64 {
	var total float64
	for _, o := range e.Orders {
		total += o.FilledSize
	}
	return total
}

// FailedOrders returns orders that did not complete successfully.
func (e Execution) FailedOrders() []OrderResult {
	var failed []OrderResult
	for _, o := range e.Orders {
		if o.Status == OrderStatusCancelled || o.Status == OrderStatusRejected {
			failed = append(failed, o)
		}
	}
	return failed
}
