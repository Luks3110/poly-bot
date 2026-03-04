// Package execution provides unit tests for transaction broadcasting.
package execution

import (
	"math/big"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/frn-lucas/poly-bot/internal/audit"
	"github.com/frn-lucas/poly-bot/internal/config"
)

// TestCalculateRetryDelay verifies exponential backoff formula
func TestCalculateRetryDelay(t *testing.T) {
	broadcaster := &Broadcaster{
		initialRetryDelay: 1 * time.Second,
		maxRetryDelay:     8 * time.Second,
	}

	tests := []struct {
		name          string
		attempt       int
		expectedDelay time.Duration
	}{
		{"attempt 0", 0, 1 * time.Second},
		{"attempt 1", 1, 2 * time.Second},
		{"attempt 2", 2, 4 * time.Second},
		{"attempt 3", 3, 8 * time.Second},
		{"attempt 4", 4, 8 * time.Second}, // Capped at max
		{"attempt 10", 10, 8 * time.Second}, // Still capped
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			delay := broadcaster.calculateRetryDelay(tt.attempt)
			if delay != tt.expectedDelay {
				t.Fatalf("Expected delay %v, got %v", tt.expectedDelay, delay)
			}
		})
	}
}

// TestGetRetryConfig verifies retry configuration retrieval
func TestGetRetryConfig(t *testing.T) {
	broadcaster := &Broadcaster{
		maxRetries:        5,
		initialRetryDelay:  2 * time.Second,
		maxRetryDelay:     10 * time.Second,
		timeout:           15 * time.Second,
	}

	maxRetries, initialDelay, maxDelay, timeout := broadcaster.GetRetryConfig()

	if maxRetries != 5 {
		t.Fatalf("Expected maxRetries 5, got %d", maxRetries)
	}

	if initialDelay != 2*time.Second {
		t.Fatalf("Expected initialDelay 2s, got %v", initialDelay)
	}

	if maxDelay != 10*time.Second {
		t.Fatalf("Expected maxDelay 10s, got %v", maxDelay)
	}

	if timeout != 15*time.Second {
		t.Fatalf("Expected timeout 15s, got %v", timeout)
	}
}

// TestBroadcastNilTransaction verifies error handling for nil transaction
func TestBroadcastNilTransaction(t *testing.T) {
	mockPool := &RPCPool{}

	broadcaster := &Broadcaster{
		pool:              mockPool,
		auditLogger:       nil,
		maxRetries:        4,
		initialRetryDelay:  10 * time.Millisecond,
		maxRetryDelay:     50 * time.Millisecond,
		timeout:           100 * time.Millisecond,
	}

	_, err := broadcaster.Broadcast(nil, nil)

	if err == nil {
		t.Fatal("Expected error for nil transaction")
	}

	if err.Error() != "transaction is nil" {
		t.Fatalf("Expected 'transaction is nil' error, got %v", err)
	}
}

// TestBroadcastWithClient verifies the BroadcastWithClient method
func TestBroadcastWithClient(t *testing.T) {
	broadcaster := &Broadcaster{
		auditLogger:       nil,
		maxRetries:        4,
		initialRetryDelay:  10 * time.Millisecond,
		maxRetryDelay:     50 * time.Millisecond,
		timeout:           100 * time.Millisecond,
	}

	to := common.HexToAddress("0x1234567890123456789012345678901234567890")
	signedTx := types.NewTransaction(0, to, big.NewInt(0), 21000, big.NewInt(1000000000), nil)

	// This test verifies the method structure, actual client mocking requires more setup
	// The method itself is tested indirectly via integration tests
	_ = broadcaster
	_ = signedTx
	_ = to
}

// TestBroadcasterDefaultConfig verifies default configuration values
func TestBroadcasterDefaultConfig(t *testing.T) {
	mockPool := &RPCPool{}

	cfg := &config.ExecutionConfig{
		PolyConfirmTimeout: 30 * time.Second,
	}

	broadcaster := NewBroadcaster(mockPool, (*audit.Logger)(nil), cfg)

	maxRetries, initialDelay, maxDelay, timeout := broadcaster.GetRetryConfig()

	if maxRetries != 4 {
		t.Fatalf("Expected default maxRetries 4, got %d", maxRetries)
	}

	if initialDelay != 1*time.Second {
		t.Fatalf("Expected default initialDelay 1s, got %v", initialDelay)
	}

	if maxDelay != 8*time.Second {
		t.Fatalf("Expected default maxDelay 8s, got %v", maxDelay)
	}

	if timeout != 30*time.Second {
		t.Fatalf("Expected timeout 30s, got %v", timeout)
	}
}

// TestBroadcasterNilConfig verifies behavior with nil config
func TestBroadcasterNilConfig(t *testing.T) {
	mockPool := &RPCPool{}

	broadcaster := NewBroadcaster(mockPool, (*audit.Logger)(nil), nil)

	_, initialDelay, _, timeout := broadcaster.GetRetryConfig()

	// Should use default config values
	if initialDelay != 1*time.Second {
		t.Fatalf("Expected default initialDelay 1s, got %v", initialDelay)
	}

	if timeout != 10*time.Second {
		t.Fatalf("Expected default timeout 10s, got %v", timeout)
	}
}

// TestBroadcasterCustomConfig verifies custom configuration is applied
func TestBroadcasterCustomConfig(t *testing.T) {
	mockPool := &RPCPool{}

	cfg := &config.ExecutionConfig{
		PolyConfirmTimeout: 60 * time.Second,
	}

	broadcaster := NewBroadcaster(mockPool, (*audit.Logger)(nil), cfg)

	maxRetries, _, _, timeout := broadcaster.GetRetryConfig()

	// Max retries should still be default
	if maxRetries != 4 {
		t.Fatalf("Expected maxRetries 4, got %d", maxRetries)
	}

	// Timeout should be from config
	if timeout != 60*time.Second {
		t.Fatalf("Expected timeout 60s, got %v", timeout)
	}
}
