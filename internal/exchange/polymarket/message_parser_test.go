// Package polymarket provides tests for message parsing.
package polymarket

import (
	"testing"

	"github.com/vmihailenco/msgpack/v5"
)

func TestParseJSONMessage(t *testing.T) {
	tests := []struct {
		name     string
		json     string
		wantType string
		wantID   string
		wantErr  bool
	}{
		{
			name: "valid orderbook_update JSON",
			json: `{"type":"orderbook_update","asset_id":"market123","sequence":1,"data":{"side":"buy","price":0.65,"size":100,"sequence":1}}`,
			wantType: "orderbook_update",
			wantID:   "market123",
			wantErr:  false,
		},
		{
			name: "valid snapshot JSON",
			json: `{"type":"snapshot","asset_id":"market456","data":{"bids":[{"price":0.60,"size":200}],"asks":[{"price":0.65,"size":150}]}}`,
			wantType: "snapshot",
			wantID:   "market456",
			wantErr:  false,
		},
		{
			name:    "invalid JSON",
			json:    `{"type":"invalid", missing closing brace`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, err := ParseMessage([]byte(tt.json))
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseMessage() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if msg.Type != tt.wantType {
					t.Errorf("ParseMessage() Type = %v, want %v", msg.Type, tt.wantType)
				}
				if msg.MarketID != tt.wantID {
					t.Errorf("ParseMessage() MarketID = %v, want %v", msg.MarketID, tt.wantID)
				}
			}
		})
	}
}

func TestParseMessagePackMessage(t *testing.T) {
	tests := []struct {
		name     string
		msgType  string
		marketID string
		sequence uint64
	}{
		{
			name:     "orderbook_update MessagePack",
			msgType:  "orderbook_update",
			marketID: "market789",
			sequence: 42,
		},
		{
			name:     "snapshot MessagePack",
			msgType:  "snapshot",
			marketID: "market101",
			sequence: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create WSMessage
			msg := &WSMessage{
				Type:     tt.msgType,
				MarketID: tt.marketID,
				Sequence: tt.sequence,
			}

			// Marshal to MessagePack
			data, err := msgpack.Marshal(msg)
			if err != nil {
				t.Fatalf("msgpack.Marshal() error = %v", err)
			}

			// Parse back
			parsed, err := ParseMessage(data)
			if err != nil {
				t.Errorf("ParseMessage() error = %v", err)
				return
			}

			if parsed.Type != tt.msgType {
				t.Errorf("ParseMessage() Type = %v, want %v", parsed.Type, tt.msgType)
			}
			if parsed.MarketID != tt.marketID {
				t.Errorf("ParseMessage() MarketID = %v, want %v", parsed.MarketID, tt.marketID)
			}
			if parsed.Sequence != tt.sequence {
				t.Errorf("ParseMessage() Sequence = %v, want %v", parsed.Sequence, tt.sequence)
			}
		})
	}
}

func TestHeartbeatDetection(t *testing.T) {
	tests := []struct {
		name string
		msg  *WSMessage
		want bool
	}{
		{
			name: "heartbeat message",
			msg: &WSMessage{Type: "heartbeat"},
			want: true,
		},
		{
			name: "orderbook_update message",
			msg:  &WSMessage{Type: "orderbook_update"},
			want: false,
		},
		{
			name: "snapshot message",
			msg:  &WSMessage{Type: "snapshot"},
			want: false,
		},
		{
			name: "nil message",
			msg:  nil,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsHeartbeat(tt.msg); got != tt.want {
				t.Errorf("IsHeartbeat() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMessagePackFallback(t *testing.T) {
	// Create valid MessagePack message
	msg := &WSMessage{
		Type:     "orderbook_update",
		MarketID: "market_fallback",
		Sequence: 100,
	}

	data, err := msgpack.Marshal(msg)
	if err != nil {
		t.Fatalf("msgpack.Marshal() error = %v", err)
	}

	// Parse should succeed using MessagePack fallback (JSON will fail on this binary data)
	parsed, err := ParseMessage(data)
	if err != nil {
		t.Errorf("ParseMessage() error = %v", err)
		return
	}

	if parsed.Type != "orderbook_update" {
		t.Errorf("ParseMessage() Type = %v, want orderbook_update", parsed.Type)
	}
	if parsed.MarketID != "market_fallback" {
		t.Errorf("ParseMessage() MarketID = %v, want market_fallback", parsed.MarketID)
	}
	if parsed.Sequence != 100 {
		t.Errorf("ParseMessage() Sequence = %v, want 100", parsed.Sequence)
	}
}

func TestBothFormatsFail(t *testing.T) {
	// Create malformed binary data (not valid JSON or MessagePack)
	malformedData := []byte{0xFF, 0xFE, 0xFD, 0xFC}

	_, err := ParseMessage(malformedData)
	if err == nil {
		t.Error("ParseMessage() expected error for malformed data, got nil")
	}
}

func TestParseOrderbookUpdate(t *testing.T) {
	tests := []struct {
		name        string
		msg         *WSMessage
		wantUpdate  *OrderbookUpdateData
		wantErr     bool
	}{
		{
			name: "valid orderbook_update",
			msg: &WSMessage{
				Type: "orderbook_update",
				Data: []byte(`{"side":"buy","price":0.65,"size":100,"sequence":1}`),
			},
			wantUpdate: &OrderbookUpdateData{
				Side:     "buy",
				Price:    0.65,
				Size:     100,
				Sequence: 1,
			},
			wantErr: false,
		},
		{
			name: "wrong message type",
			msg: &WSMessage{
				Type: "snapshot",
				Data: []byte(`{"side":"buy","price":0.65,"size":100,"sequence":1}`),
			},
			wantUpdate: nil,
			wantErr: true,
		},
		{
			name: "nil message",
			msg:  nil,
			wantUpdate: nil,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseOrderbookUpdate(tt.msg)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseOrderbookUpdate() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if tt.wantUpdate != nil {
				if got == nil {
					t.Error("ParseOrderbookUpdate() expected non-nil result")
					return
				}
				if got.Side != tt.wantUpdate.Side {
					t.Errorf("ParseOrderbookUpdate() Side = %v, want %v", got.Side, tt.wantUpdate.Side)
				}
				if got.Price != tt.wantUpdate.Price {
					t.Errorf("ParseOrderbookUpdate() Price = %v, want %v", got.Price, tt.wantUpdate.Price)
				}
				if got.Size != tt.wantUpdate.Size {
					t.Errorf("ParseOrderbookUpdate() Size = %v, want %v", got.Size, tt.wantUpdate.Size)
				}
				if got.Sequence != tt.wantUpdate.Sequence {
					t.Errorf("ParseOrderbookUpdate() Sequence = %v, want %v", got.Sequence, tt.wantUpdate.Sequence)
				}
			}
		})
	}
}

func TestParseOrderbookSnapshot(t *testing.T) {
	tests := []struct {
		name        string
		msg         *WSMessage
		wantSnapshot *OrderbookSnapshotData
		wantErr     bool
	}{
		{
			name: "valid snapshot",
			msg: &WSMessage{
				Type: "snapshot",
				Data: []byte(`{"bids":[{"price":0.60,"size":200}],"asks":[{"price":0.65,"size":150}]}`),
			},
			wantSnapshot: &OrderbookSnapshotData{
				Bids: []OrderBookLevel{{Price: 0.60, Size: 200}},
				Asks: []OrderBookLevel{{Price: 0.65, Size: 150}},
			},
			wantErr: false,
		},
		{
			name: "wrong message type",
			msg: &WSMessage{
				Type: "orderbook_update",
				Data: []byte(`{"bids":[{"price":0.60,"size":200}],"asks":[{"price":0.65,"size":150}]}`),
			},
			wantSnapshot: nil,
			wantErr: true,
		},
		{
			name: "nil message",
			msg:  nil,
			wantSnapshot: nil,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseOrderbookSnapshot(tt.msg)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseOrderbookSnapshot() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if tt.wantSnapshot != nil {
				if got == nil {
					t.Error("ParseOrderbookSnapshot() expected non-nil result")
					return
				}
				if len(got.Bids) != len(tt.wantSnapshot.Bids) {
					t.Errorf("ParseOrderbookSnapshot() Bids length = %v, want %v", len(got.Bids), len(tt.wantSnapshot.Bids))
				}
				if len(got.Asks) != len(tt.wantSnapshot.Asks) {
					t.Errorf("ParseOrderbookSnapshot() Asks length = %v, want %v", len(got.Asks), len(tt.wantSnapshot.Asks))
				}
			}
		})
	}
}

func TestParseTrade(t *testing.T) {
	tests := []struct {
		name  string
		msg   *WSMessage
		want  error
	}{
		{
			name: "valid trade",
			msg: &WSMessage{
				Type: "trade",
				Data: []byte(`{"price":0.65,"size":100,"side":"buy"}`),
			},
			want: nil,
		},
		{
			name: "wrong message type",
			msg: &WSMessage{
				Type: "snapshot",
				Data: []byte(`{"price":0.65,"size":100,"side":"buy"}`),
			},
			want: nil,
		},
		{
			name: "nil message",
			msg:  nil,
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseTrade(tt.msg)
			if tt.want == nil && tt.msg != nil && tt.msg.Type == "trade" {
				if err != nil {
					t.Errorf("ParseTrade() error = %v", err)
				}
				if got == nil {
					t.Error("ParseTrade() expected map, got nil")
				}
			} else if tt.msg == nil || tt.msg.Type != "trade" {
				if err == nil {
					t.Error("ParseTrade() expected error, got nil")
				}
			}
		})
	}
}
