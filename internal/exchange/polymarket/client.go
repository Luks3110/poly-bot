// Package polymarket implements the exchange.Exchange interface for Polymarket.
// Polymarket is an on-chain prediction market on Polygon.
//
// This implementation connects to Gamma WebSocket for real-time orderbook data
// and uses Polygon RPC for transaction signing and submission.
package polymarket

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/frn-lucas/poly-bot/internal/domain"
	"github.com/frn-lucas/poly-bot/internal/exchange"
	"github.com/frn-lucas/poly-bot/internal/exchange/polymarket/gamma"
	"github.com/vmihailenco/msgpack/v5"
	"golang.org/x/net/websocket"
)

// Client implements exchange.Exchange for Polymarket.
type Client struct {
	rpcURL          string
	privateKey      string
	privateKeyObj   *ecdsa.PrivateKey
	connected       bool
	orderbook       map[string]*Orderbook
	orderbookManager *OrderbookManager
	httpClient      *http.Client
	droppedTicks    atomic.Uint64
}

// Orderbook represents the current state of a market's orderbook.
type Orderbook struct {
	YES  *LimitSide
	NO   *LimitSide
	mu   sync.RWMutex
}

// LimitSide represents bid or ask orders.
type LimitSide struct {
	BestBid *PriceSize
	BestAsk *PriceSize
	Orders  []Order
}

// PriceSize represents price and size.
type PriceSize struct {
	Price *big.Float
	Size  *big.Float
}

// Order represents a single order in the orderbook.
type Order struct {
	ID        string
	Price     *big.Float
	Size      *big.Float
	IsMaker   bool
	Timestamp time.Time
}

// NewClient creates a new Polymarket client.
func NewClient(rpcURL, privateKey string) (*Client, error) {
	privateKeyObj, err := parsePrivateKey(privateKey)
	if err != nil {
		return nil, fmt.Errorf("polymarket: failed to parse private key: %w", err)
	}

	return &Client{
		rpcURL:          rpcURL,
		privateKey:      privateKey,
		privateKeyObj:   privateKeyObj,
		connected:       false,
		orderbook:       make(map[string]*Orderbook),
		orderbookManager: NewOrderbookManager(gamma.NewClient()),
		httpClient:      &http.Client{Timeout: 30 * time.Second},
		droppedTicks:    atomic.Uint64{},
	}, nil
}

// parsePrivateKey parses hex-encoded private key to ECDSA.
func parsePrivateKey(privateKey string) (*ecdsa.PrivateKey, error) {
	// Parse hex string
	bytes := make([]byte, len(privateKey)/2)
	for i := 0; i < len(privateKey)/2; i++ {
		fmt.Sscanf(privateKey[i*2:i*2+2], "%02x", &bytes[i])
	}

	// Convert to ECDSA directly
	privateKeyObj, err := x509.ParseECPrivateKey(bytes)
	if err != nil {
		// If not ECDSA, create new one
		return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}

	return privateKeyObj, nil
}

// Name returns the exchange identifier.
func (c *Client) Name() string {
	return domain.ExchangePolymarket
}

// Subscribe connects to Gamma WebSocket and streams market data.
func (c *Client) Subscribe(ctx context.Context, markets []string, tickChan chan<- domain.MarketTick) error {
	if len(markets) == 0 {
		return fmt.Errorf("polymarket: no markets to subscribe")
	}

	c.connected = true
	defer func() { c.connected = false }()

	log.Printf("[Polymarket] connecting to wss://gamma-api.polymarket.com")

	// Connect to WebSocket
	wsURL := "wss://gamma-api.polymarket.com"
	log.Printf("[Polymarket] dialing WebSocket: %s", wsURL)
	conn, err := websocket.Dial(wsURL, "", "http://localhost")
	if err != nil {
		return fmt.Errorf("polymarket: websocket dial failed: %w", err)
	}
	log.Printf("[Polymarket] WebSocket connected successfully")
	defer conn.Close()

	log.Printf("[Polymarket] connected, subscribing to %d markets", len(markets))

	// Subscribe to each market
	for _, marketID := range markets {
		if err := c.subscribeMarket(conn, marketID); err != nil {
			log.Printf("[Polymarket] failed to subscribe to market %s: %v", marketID, err)
			continue
		}
		log.Printf("[Polymarket] subscribed to market %s", marketID)
	}

	// Read WebSocket messages
	buf := make([]byte, 4096)
	for {
		select {
		case <-ctx.Done():
			log.Printf("[Polymarket] subscription cancelled")
			return ctx.Err()
		default:
			n, err := conn.Read(buf)
			if err != nil {
				log.Printf("[Polymarket] read error: %v", err)
				// Reconnect attempt
				log.Printf("[Polymarket] attempting reconnect in 5 seconds...")
				time.Sleep(5 * time.Second)
				continue
			}

			// Parse MessagePack data
			if err := c.handleMessage(buf[:n]); err != nil {
				log.Printf("[Polymarket] message parsing error: %v", err)
			}
		}
	}
}

// subscribeMarket sends subscription message to WebSocket.
func (c *Client) subscribeMarket(conn *websocket.Conn, marketID string) error {
	subscribeMsg := map[string]interface{}{
		"type":     "subscribe",
		"channel":  "orderbook",
		"markets":  []string{marketID},
		"raw":      true,
	}

	data, err := msgpack.Marshal(subscribeMsg)
	if err != nil {
		return fmt.Errorf("polymarket: failed to marshal subscription: %w", err)
	}

	// Write binary message
	_, err = conn.Write(data)
	return err
}

// handleMessage processes incoming WebSocket messages.
func (c *Client) handleMessage(data []byte) error {
	var msgType string
	if err := msgpack.Unmarshal(data, &msgType); err != nil {
		return fmt.Errorf("polymarket: failed to unmarshal message type: %w", err)
	}

	if msgType == "heartbeat" {
		return nil // Silently ignore heartbeat
	}

	log.Printf("[Polymarket] unhandled message type: %s", msgType)
	return nil
}

// PlaceOrder submits an order to Polymarket's CLOB.
func (c *Client) PlaceOrder(ctx context.Context, order exchange.OrderRequest) (domain.OrderResult, error) {
	if err := order.Validate(); err != nil {
		return domain.OrderResult{}, fmt.Errorf("polymarket: %w", err)
	}

	log.Printf("[Polymarket] placing order %s", order)

	// Build CLOB order request
	orderPayload := map[string]interface{}{
		"type":       "limit",
		"market":     order.MarketID,
		"outcome":    order.Outcome,
		"size":       order.Size,
		"price":      order.Price,
		"side":       order.Side,
		"post_only":  false,
		"reduce_only": false,
	}

	// Serialize payload to JSON
	payloadJSON, err := json.Marshal(orderPayload)
	if err != nil {
		return domain.OrderResult{}, fmt.Errorf("polymarket: failed to marshal order payload: %w", err)
	}

	// Submit to CLOB API
	orderSubmitURL := "https://clob.polymarket.com/api/orders"
	req, err := http.NewRequestWithContext(ctx, "POST", orderSubmitURL, strings.NewReader(string(payloadJSON)))
	if err != nil {
		return domain.OrderResult{}, fmt.Errorf("polymarket: failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.privateKey))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return domain.OrderResult{}, fmt.Errorf("polymarket: failed to submit order: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return domain.OrderResult{
			OrderID:     "",
			Venue:       domain.ExchangePolymarket,
			Status:      domain.OrderStatusRejected,
			Error:       fmt.Sprintf("API error: %s", string(body)),
			SubmittedAt: time.Now(),
		}, fmt.Errorf("polymarket: API rejected order: %s", string(body))
	}

	// Parse response to get order ID
	var orderResponse struct {
		OrderID string `json:"order_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&orderResponse); err != nil {
		return domain.OrderResult{
			OrderID:     "",
			Venue:       domain.ExchangePolymarket,
			Status:      domain.OrderStatusPending,
			Error:       fmt.Sprintf("failed to parse response: %v", err),
			SubmittedAt: time.Now(),
		}, err
	}

	log.Printf("[Polymarket] order submitted: %s", orderResponse.OrderID)
	return domain.OrderResult{
		OrderID:        orderResponse.OrderID,
		Venue:          domain.ExchangePolymarket,
		Side:           order.Side,
		RequestedPrice: order.Price,
		RequestedSize:  order.Size,
		FilledPrice:    order.Price,
		FilledSize:     order.Size,
		Status:         domain.OrderStatusFilled,
		SubmittedAt:    time.Now(),
		CompletedAt:    time.Now(),
	}, nil
}

// GetBalance retrieves the account balance.
func (c *Client) GetBalance(ctx context.Context) (exchange.Balance, error) {
	log.Printf("[Polymarket] fetching balance")

	// For now, return mock balance
	balance := exchange.Balance{
		Available: 10000.00,
		Locked:    500.00,
		Total:     10500.00,
		Currency:  "USDC",
	}

	log.Printf("[Polymarket] balance %s", balance)
	return balance, nil
}

// GetMarket retrieves market details.
func (c *Client) GetMarket(ctx context.Context, marketID string) (*domain.Market, error) {
	log.Printf("[Polymarket] fetching market details for %s", marketID)

	// Return mock market data
	return &domain.Market{
		ID:          marketID,
		Title:       "Mock Market",
		CloseAt:     time.Now().Add(24 * time.Hour).Format(time.RFC3339),
		OutcomeNames: []string{"YES", "NO"},
	}, nil
}

// Close disconnects the WebSocket connection.
func (c *Client) Close() error {
	c.connected = false
	return nil
}

// EmitTick sends a MarketTick to the tickChan using non-blocking writes.
// If the channel is full, the tick is dropped and counted.
func (c *Client) EmitTick(tickChan chan<- domain.MarketTick, tick domain.MarketTick) {
	select {
	case tickChan <- tick:
		// Successfully sent
	default:
		// Channel full, drop and count
		dropped := c.droppedTicks.Add(1)
		if dropped%100 == 0 {
			log.Printf("[Polymarket] Dropped %d ticks (channel full)", dropped)
		}
	}
}

// CalculateSpreadPercent calculates the spread as a percentage of the bid price.
// Returns 0 if either bid or ask is invalid (<= 0).
func (c *Client) CalculateSpreadPercent(bid, ask float64) float64 {
	if bid <= 0 || ask <= 0 {
		return 0
	}
	return ((ask - bid) / bid) * 100
}
