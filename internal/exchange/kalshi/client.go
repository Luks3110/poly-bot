// Package kalshi implements the exchange.Exchange interface for Kalshi.
// Kalshi is a CFTC-regulated centralized prediction market.
//
// This is a STUB implementation. Real integration requires:
// - REST API for authentication, orders, and balance
// - WebSocket connection for real-time market data
// - API key authentication with signature
package kalshi

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/frn-lucas/poly-bot/internal/domain"
	"github.com/frn-lucas/poly-bot/internal/exchange"
)

// Client implements exchange.Exchange for Kalshi.
// STUB: Real implementation will use Kalshi REST and WebSocket APIs.
type Client struct {
	apiKey    string
	apiSecret string
	connected bool
}

// NewClient creates a new Kalshi client.
//
// Parameters:
//   - apiKey: Kalshi API key
//   - apiSecret: Kalshi API secret for request signing
//
// STUB: Credentials are stored but not validated until real implementation.
func NewClient(apiKey, apiSecret string) *Client {
	return &Client{
		apiKey:    apiKey,
		apiSecret: apiSecret,
		connected: false,
	}
}

// Name returns the exchange identifier.
func (c *Client) Name() string {
	return domain.ExchangeKalshi
}

// Subscribe connects to Kalshi WebSocket and streams market data.
// STUB: Emits mock ticks every second for demonstration.
//
// Real implementation will:
// - Authenticate via REST API to get session token
// - Connect to wss://trading-api.kalshi.com/trade-api/ws/v2
// - Subscribe to orderbook channels for each market ticker
// - Parse and emit MarketTick for bid/ask updates
func (c *Client) Subscribe(ctx context.Context, markets []string, tickChan chan<- domain.MarketTick) error {
	if len(markets) == 0 {
		return fmt.Errorf("kalshi: no markets to subscribe")
	}

	c.connected = true
	defer func() { c.connected = false }()

	log.Printf("[STUB] kalshi: subscribing to %d markets via WebSocket", len(markets))
	for _, m := range markets {
		log.Printf("[STUB] kalshi: subscribed to ticker %s", m)
	}

	// STUB: Emit mock ticks until context is cancelled
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Printf("[STUB] kalshi: subscription cancelled")
			return ctx.Err()

		case t := <-ticker.C:
			// Emit mock ticks for each market
			for _, marketTicker := range markets {
				// Emit YES tick
				yesTick := domain.MarketTick{
					EventID:   marketTicker,
					Outcome:   domain.OutcomeYes,
					BidPrice:  0.51, // STUB: fixed mock prices (slightly different from Polymarket)
					AskPrice:  0.53,
					BidSize:   2000.0,
					AskSize:   1500.0,
					Exchange:  domain.ExchangeKalshi,
					Timestamp: t,
				}

				select {
				case tickChan <- yesTick:
				default:
					log.Printf("[STUB] kalshi: tick channel full, dropping tick")
				}

				// Emit NO tick
				noTick := domain.MarketTick{
					EventID:   marketTicker,
					Outcome:   domain.OutcomeNo,
					BidPrice:  0.47,
					AskPrice:  0.49,
					BidSize:   1800.0,
					AskSize:   1200.0,
					Exchange:  domain.ExchangeKalshi,
					Timestamp: t,
				}

				select {
				case tickChan <- noTick:
				default:
					log.Printf("[STUB] kalshi: tick channel full, dropping tick")
				}
			}
		}
	}
}

// PlaceOrder submits an order to Kalshi.
// STUB: Returns mock filled order immediately.
//
// Real implementation will:
// - Authenticate request with API signature
// - POST to /trade-api/v2/portfolio/orders
// - Poll for fill status or use WebSocket updates
func (c *Client) PlaceOrder(ctx context.Context, order exchange.OrderRequest) (domain.OrderResult, error) {
	if err := order.Validate(); err != nil {
		return domain.OrderResult{}, fmt.Errorf("kalshi: %w", err)
	}

	log.Printf("[STUB] kalshi: placing order %s", order)

	// STUB: Return mock successful fill
	now := time.Now()
	result := domain.OrderResult{
		OrderID:        fmt.Sprintf("kalshi-stub-%d", now.UnixNano()),
		Venue:          domain.ExchangeKalshi,
		Side:           order.Side,
		RequestedPrice: order.Price,
		RequestedSize:  order.Size,
		FilledPrice:    order.Price, // STUB: perfect fill
		FilledSize:     order.Size,
		Status:         domain.OrderStatusFilled,
		SubmittedAt:    now,
		CompletedAt:    now.Add(50 * time.Millisecond), // STUB: instant fill
	}

	log.Printf("[STUB] kalshi: order filled %s", result)
	return result, nil
}

// GetBalance retrieves the account balance from Kalshi.
// STUB: Returns mock balance.
//
// Real implementation will:
// - GET /trade-api/v2/portfolio/balance with authentication
// - Parse available and reserved amounts
func (c *Client) GetBalance(ctx context.Context) (exchange.Balance, error) {
	log.Printf("[STUB] kalshi: fetching balance")

	// STUB: Return mock balance
	balance := exchange.Balance{
		Available: 15000.00, // STUB: $15,000 USD
		Locked:    1000.00,
		Total:     16000.00,
		Currency:  "USD",
	}

	log.Printf("[STUB] kalshi: balance %s", balance)
	return balance, nil
}

// Ensure Client implements exchange.Exchange at compile time.
var _ exchange.Exchange = (*Client)(nil)
