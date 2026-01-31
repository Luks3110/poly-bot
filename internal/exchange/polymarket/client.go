// Package polymarket implements the exchange.Exchange interface for Polymarket.
// Polymarket is an on-chain prediction market on Polygon.
//
// This is a STUB implementation. Real integration requires:
// - Gamma WebSocket connection for orderbook data
// - On-chain transaction signing and submission via Polygon RPC
// - CLOB (Central Limit Order Book) interaction
package polymarket

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/frn-lucas/poly-bot/internal/domain"
	"github.com/frn-lucas/poly-bot/internal/exchange"
)

// Client implements exchange.Exchange for Polymarket.
// STUB: Real implementation will connect to Gamma WebSocket and Polygon RPC.
type Client struct {
	rpcURL     string
	privateKey string
	connected  bool
}

// NewClient creates a new Polymarket client.
//
// Parameters:
//   - rpcURL: Polygon RPC endpoint URL (e.g., "https://polygon-rpc.com")
//   - privateKey: Hex-encoded private key for signing transactions
//
// STUB: Credentials are stored but not validated until real implementation.
func NewClient(rpcURL, privateKey string) *Client {
	return &Client{
		rpcURL:     rpcURL,
		privateKey: privateKey,
		connected:  false,
	}
}

// Name returns the exchange identifier.
func (c *Client) Name() string {
	return domain.ExchangePolymarket
}

// Subscribe connects to Gamma WebSocket and streams market data.
// STUB: Emits mock ticks every second for demonstration.
//
// Real implementation will:
// - Connect to wss://gamma-api.polymarket.com
// - Subscribe to orderbook channels for each market
// - Parse and emit MarketTick for bid/ask updates
func (c *Client) Subscribe(ctx context.Context, markets []string, tickChan chan<- domain.MarketTick) error {
	if len(markets) == 0 {
		return fmt.Errorf("polymarket: no markets to subscribe")
	}

	c.connected = true
	defer func() { c.connected = false }()

	log.Printf("[STUB] polymarket: subscribing to %d markets via Gamma WebSocket", len(markets))
	for _, m := range markets {
		log.Printf("[STUB] polymarket: subscribed to market %s", m)
	}

	// STUB: Emit mock ticks until context is cancelled
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Printf("[STUB] polymarket: subscription cancelled")
			return ctx.Err()

		case t := <-ticker.C:
			// Emit mock ticks for each market
			for _, marketID := range markets {
				// Emit YES tick
				yesTick := domain.MarketTick{
					EventID:   marketID,
					Outcome:   domain.OutcomeYes,
					BidPrice:  0.50, // STUB: fixed mock prices
					AskPrice:  0.52,
					BidSize:   1000.0,
					AskSize:   500.0,
					Exchange:  domain.ExchangePolymarket,
					Timestamp: t,
				}

				select {
				case tickChan <- yesTick:
				default:
					log.Printf("[STUB] polymarket: tick channel full, dropping tick")
				}

				// Emit NO tick
				noTick := domain.MarketTick{
					EventID:   marketID,
					Outcome:   domain.OutcomeNo,
					BidPrice:  0.48,
					AskPrice:  0.50,
					BidSize:   800.0,
					AskSize:   600.0,
					Exchange:  domain.ExchangePolymarket,
					Timestamp: t,
				}

				select {
				case tickChan <- noTick:
				default:
					log.Printf("[STUB] polymarket: tick channel full, dropping tick")
				}
			}
		}
	}
}

// PlaceOrder submits an order to Polymarket.
// STUB: Returns mock filled order immediately.
//
// Real implementation will:
// - Build order struct per CLOB specification
// - Sign order with private key
// - Submit to Polymarket CLOB API
// - Wait for on-chain confirmation
func (c *Client) PlaceOrder(ctx context.Context, order exchange.OrderRequest) (domain.OrderResult, error) {
	if err := order.Validate(); err != nil {
		return domain.OrderResult{}, fmt.Errorf("polymarket: %w", err)
	}

	log.Printf("[STUB] polymarket: placing order %s", order)

	// STUB: Return mock successful fill
	now := time.Now()
	result := domain.OrderResult{
		OrderID:        fmt.Sprintf("poly-stub-%d", now.UnixNano()),
		Venue:          domain.ExchangePolymarket,
		Side:           order.Side,
		RequestedPrice: order.Price,
		RequestedSize:  order.Size,
		FilledPrice:    order.Price, // STUB: perfect fill
		FilledSize:     order.Size,
		Status:         domain.OrderStatusFilled,
		SubmittedAt:    now,
		CompletedAt:    now.Add(100 * time.Millisecond), // STUB: instant fill
	}

	log.Printf("[STUB] polymarket: order filled %s", result)
	return result, nil
}

// GetBalance retrieves the account balance from Polymarket.
// STUB: Returns mock balance.
//
// Real implementation will:
// - Query USDC balance on Polygon for the configured address
// - Query locked amounts in open orders via CLOB API
func (c *Client) GetBalance(ctx context.Context) (exchange.Balance, error) {
	log.Printf("[STUB] polymarket: fetching balance")

	// STUB: Return mock balance
	balance := exchange.Balance{
		Available: 10000.00, // STUB: $10,000 USDC
		Locked:    500.00,
		Total:     10500.00,
		Currency:  "USDC",
	}

	log.Printf("[STUB] polymarket: balance %s", balance)
	return balance, nil
}

// Ensure Client implements exchange.Exchange at compile time.
var _ exchange.Exchange = (*Client)(nil)
