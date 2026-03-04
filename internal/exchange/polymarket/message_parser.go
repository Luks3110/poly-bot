// Package polymarket provides message parsing for Gamma WebSocket data.
// Supports both JSON (primary) and MessagePack (fallback) formats.
package polymarket

import (
	"encoding/json"
	"fmt"
	"log"

	"github.com/vmihailenco/msgpack/v5"
)

// WSMessage represents a common WebSocket message structure for all message types.
// Supports both JSON and MessagePack encoding.
type WSMessage struct {
	Type     string `json:"type" msgpack:"type"`
	MarketID string `json:"asset_id" msgpack:"asset_id"` // CLOB uses "asset_id"
	Sequence uint64 `json:"sequence" msgpack:"sequence,omitempty"`
	Data     []byte `json:"data" msgpack:"data"` // Raw data for specific type
}

// OrderBookLevel represents a single price level in orderbook.
type OrderBookLevel struct {
	Price  float64 `json:"price" msgpack:"price"`
	Size   float64 `json:"size" msgpack:"size"`
	Orders int     `json:"orders" msgpack:"orders,omitempty"`
}

// OrderbookUpdateData represents an incremental orderbook update message.
type OrderbookUpdateData struct {
	Side     string  `json:"side" msgpack:"side"`
	Price    float64 `json:"price" msgpack:"price"`
	Size     float64 `json:"size" msgpack:"size"`
	Sequence uint64  `json:"sequence" msgpack:"sequence"`
}

// OrderbookSnapshotData represents a full orderbook snapshot message.
type OrderbookSnapshotData struct {
	Bids []OrderBookLevel `json:"bids" msgpack:"bids"`
	Asks []OrderBookLevel `json:"asks" msgpack:"asks"`
}

// ParseMessage attempts to parse a WebSocket message using JSON first,
// then falls back to MessagePack if JSON parsing fails.
// Returns a WSMessage and any parsing error.
func ParseMessage(data []byte) (*WSMessage, error) {
	var msg WSMessage

	// Try JSON parsing first (primary format per CLOB API docs)
	if err := json.Unmarshal(data, &msg); err == nil {
		return &msg, nil
	}

	// Fall back to MessagePack if JSON fails
	if err := msgpack.Unmarshal(data, &msg); err != nil {
		// Log debug info for both parsers failing
		debugData := data
		if len(debugData) > 100 {
			debugData = data[:100]
		}
		log.Printf("[message_parser] both JSON and MessagePack parsing failed, first 100 bytes: %x", debugData)
		return nil, fmt.Errorf("message parser: JSON failed and MessagePack failed: %w", err)
	}

	return &msg, nil
}

// IsHeartbeat returns true if the message is a heartbeat.
// Heartbeat messages should be silently ignored.
func IsHeartbeat(msg *WSMessage) bool {
	return msg != nil && msg.Type == "heartbeat"
}

// ParseOrderbookUpdate extracts an OrderbookUpdateData from WSMessage.Data.
// Returns nil if the message type is not "orderbook_update".
func ParseOrderbookUpdate(msg *WSMessage) (*OrderbookUpdateData, error) {
	if msg == nil || msg.Type != "orderbook_update" {
		return nil, fmt.Errorf("not an orderbook_update message")
	}

	var update OrderbookUpdateData
	if err := json.Unmarshal(msg.Data, &update); err == nil {
		return &update, nil
	}

	if err := msgpack.Unmarshal(msg.Data, &update); err == nil {
		return &update, nil
	}

	return nil, fmt.Errorf("message parser: failed to parse orderbook_update data")
}

// ParseOrderbookSnapshot extracts an OrderbookSnapshotData from WSMessage.Data.
// Returns nil if the message type is not "snapshot".
func ParseOrderbookSnapshot(msg *WSMessage) (*OrderbookSnapshotData, error) {
	if msg == nil || msg.Type != "snapshot" {
		return nil, fmt.Errorf("not a snapshot message")
	}

	var snapshot OrderbookSnapshotData
	if err := json.Unmarshal(msg.Data, &snapshot); err == nil {
		return &snapshot, nil
	}

	if err := msgpack.Unmarshal(msg.Data, &snapshot); err == nil {
		return &snapshot, nil
	}

	return nil, fmt.Errorf("message parser: failed to parse snapshot data")
}

// ParseTrade extracts trade data from WSMessage.Data.
// Returns nil if the message type is not "trade" (for future use).
func ParseTrade(msg *WSMessage) (map[string]interface{}, error) {
	if msg == nil || msg.Type != "trade" {
		return nil, fmt.Errorf("not a trade message")
	}

	var trade map[string]interface{}
	if err := json.Unmarshal(msg.Data, &trade); err == nil {
		return trade, nil
	}

	if err := msgpack.Unmarshal(msg.Data, &trade); err == nil {
		return trade, nil
	}

	return nil, fmt.Errorf("message parser: failed to parse trade data")
}
