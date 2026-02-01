package risk

import (
	"errors"
	"sync"
	"testing"

	"github.com/frn-lucas/poly-bot/internal/config"
)

func TestNewPositionTracker(t *testing.T) {
	cfg := config.RiskConfig{
		MaxPositionPerMarket: 1000.0,
		MaxGlobalExposure:    10000.0,
	}

	tracker := NewPositionTracker(cfg)

	if tracker == nil {
		t.Fatal("expected non-nil tracker")
	}
	if tracker.maxPositionPerMarket != 1000.0 {
		t.Errorf("expected maxPositionPerMarket=1000, got %v", tracker.maxPositionPerMarket)
	}
	if tracker.maxGlobalExposure != 10000.0 {
		t.Errorf("expected maxGlobalExposure=10000, got %v", tracker.maxGlobalExposure)
	}
}

func TestCheckPosition_WithinLimits(t *testing.T) {
	tracker := NewPositionTracker(config.RiskConfig{
		MaxPositionPerMarket: 1000.0,
		MaxGlobalExposure:    10000.0,
	})

	// Should allow position within limits
	err := tracker.CheckPosition("market1", 500.0)
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}
}

func TestCheckPosition_MarketLimitExceeded(t *testing.T) {
	tracker := NewPositionTracker(config.RiskConfig{
		MaxPositionPerMarket: 1000.0,
		MaxGlobalExposure:    10000.0,
	})

	// First add some existing position
	tracker.RecordPosition("market1", 600.0)

	// Try to add more that exceeds market limit
	err := tracker.CheckPosition("market1", 500.0)
	if err == nil {
		t.Fatal("expected error for exceeding market limit")
	}
	if !errors.Is(err, ErrMarketLimitExceeded) {
		t.Errorf("expected ErrMarketLimitExceeded, got %v", err)
	}
}

func TestCheckPosition_GlobalLimitExceeded(t *testing.T) {
	tracker := NewPositionTracker(config.RiskConfig{
		MaxPositionPerMarket: 5000.0, // High per-market limit
		MaxGlobalExposure:    1000.0, // Low global limit
	})

	// Add positions in multiple markets
	tracker.RecordPosition("market1", 400.0)
	tracker.RecordPosition("market2", 400.0)

	// Try to add more that exceeds global limit
	err := tracker.CheckPosition("market3", 300.0)
	if err == nil {
		t.Fatal("expected error for exceeding global limit")
	}
	if !errors.Is(err, ErrGlobalLimitExceeded) {
		t.Errorf("expected ErrGlobalLimitExceeded, got %v", err)
	}
}

func TestCheckPosition_NegativeSize(t *testing.T) {
	tracker := NewPositionTracker(config.RiskConfig{
		MaxPositionPerMarket: 1000.0,
		MaxGlobalExposure:    10000.0,
	})

	// Should treat negative as positive (absolute value)
	tracker.RecordPosition("market1", 900.0)
	err := tracker.CheckPosition("market1", -200.0)
	if err == nil {
		t.Fatal("expected error when adding 200 to 900 (exceeds 1000)")
	}
}

func TestRecordPosition(t *testing.T) {
	tracker := NewPositionTracker(config.RiskConfig{
		MaxPositionPerMarket: 1000.0,
		MaxGlobalExposure:    10000.0,
	})

	tracker.RecordPosition("market1", 500.0)
	pos := tracker.GetMarketExposure("market1")
	if pos != 500.0 {
		t.Errorf("expected position 500, got %v", pos)
	}

	// Update position
	tracker.RecordPosition("market1", 300.0)
	pos = tracker.GetMarketExposure("market1")
	if pos != 300.0 {
		t.Errorf("expected position 300, got %v", pos)
	}

	// Zero position should remove entry
	tracker.RecordPosition("market1", 0)
	pos = tracker.GetMarketExposure("market1")
	if pos != 0 {
		t.Errorf("expected position 0 after removal, got %v", pos)
	}
}

func TestAddPosition(t *testing.T) {
	tracker := NewPositionTracker(config.RiskConfig{
		MaxPositionPerMarket: 1000.0,
		MaxGlobalExposure:    10000.0,
	})

	tracker.RecordPosition("market1", 500.0)
	tracker.AddPosition("market1", 200.0)

	pos := tracker.GetMarketExposure("market1")
	if pos != 700.0 {
		t.Errorf("expected position 700, got %v", pos)
	}

	// Subtract
	tracker.AddPosition("market1", -300.0)
	pos = tracker.GetMarketExposure("market1")
	if pos != 400.0 {
		t.Errorf("expected position 400, got %v", pos)
	}

	// Subtract more than current (should go to zero)
	tracker.AddPosition("market1", -500.0)
	pos = tracker.GetMarketExposure("market1")
	if pos != 0 {
		t.Errorf("expected position 0 (not negative), got %v", pos)
	}
}

func TestGetExposure(t *testing.T) {
	tracker := NewPositionTracker(config.RiskConfig{
		MaxPositionPerMarket: 1000.0,
		MaxGlobalExposure:    10000.0,
	})

	tracker.RecordPosition("market1", 500.0)
	tracker.RecordPosition("market2", 300.0)
	tracker.RecordPosition("market3", 200.0)

	exposure := tracker.GetExposure()

	if len(exposure) != 3 {
		t.Errorf("expected 3 markets, got %d", len(exposure))
	}
	if exposure["market1"] != 500.0 {
		t.Errorf("expected market1=500, got %v", exposure["market1"])
	}
	if exposure["market2"] != 300.0 {
		t.Errorf("expected market2=300, got %v", exposure["market2"])
	}
	if exposure["market3"] != 200.0 {
		t.Errorf("expected market3=200, got %v", exposure["market3"])
	}

	// Verify it's a copy (modifications don't affect tracker)
	exposure["market1"] = 9999.0
	if tracker.GetMarketExposure("market1") != 500.0 {
		t.Error("GetExposure should return a copy")
	}
}

func TestGetGlobalExposure(t *testing.T) {
	tracker := NewPositionTracker(config.RiskConfig{
		MaxPositionPerMarket: 1000.0,
		MaxGlobalExposure:    10000.0,
	})

	tracker.RecordPosition("market1", 500.0)
	tracker.RecordPosition("market2", 300.0)

	global := tracker.GetGlobalExposure()
	if global != 800.0 {
		t.Errorf("expected global exposure 800, got %v", global)
	}
}

func TestMaxAvailablePosition(t *testing.T) {
	tracker := NewPositionTracker(config.RiskConfig{
		MaxPositionPerMarket: 1000.0,
		MaxGlobalExposure:    2000.0,
	})

	// No existing positions - should return per-market limit
	available := tracker.MaxAvailablePosition("market1")
	if available != 1000.0 {
		t.Errorf("expected 1000 available, got %v", available)
	}

	// Add position - should reduce available
	tracker.RecordPosition("market1", 600.0)
	available = tracker.MaxAvailablePosition("market1")
	if available != 400.0 {
		t.Errorf("expected 400 available for market1, got %v", available)
	}

	// Add positions to other markets to approach global limit
	tracker.RecordPosition("market2", 800.0)
	tracker.RecordPosition("market3", 400.0)

	// Global remaining: 2000 - 600 - 800 - 400 = 200
	// Market1 remaining: 1000 - 600 = 400
	// Should return min(200, 400) = 200
	available = tracker.MaxAvailablePosition("market1")
	if available != 200.0 {
		t.Errorf("expected 200 available (global limit), got %v", available)
	}
}

func TestReset(t *testing.T) {
	tracker := NewPositionTracker(config.RiskConfig{
		MaxPositionPerMarket: 1000.0,
		MaxGlobalExposure:    10000.0,
	})

	tracker.RecordPosition("market1", 500.0)
	tracker.RecordPosition("market2", 300.0)

	tracker.Reset()

	exposure := tracker.GetExposure()
	if len(exposure) != 0 {
		t.Errorf("expected empty positions after reset, got %d", len(exposure))
	}
	if tracker.GetGlobalExposure() != 0 {
		t.Errorf("expected zero global exposure after reset")
	}
}

func TestPositionTracker_ConcurrentAccess(t *testing.T) {
	tracker := NewPositionTracker(config.RiskConfig{
		MaxPositionPerMarket: 100000.0,
		MaxGlobalExposure:    1000000.0,
	})

	var wg sync.WaitGroup
	numGoroutines := 100
	opsPerGoroutine := 100

	// Concurrent writes
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			marketID := "market" + string(rune('A'+id%10))
			for j := 0; j < opsPerGoroutine; j++ {
				tracker.RecordPosition(marketID, float64(j))
				tracker.AddPosition(marketID, 1.0)
				_ = tracker.CheckPosition(marketID, 10.0)
			}
		}(i)
	}

	// Concurrent reads
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < opsPerGoroutine; j++ {
				_ = tracker.GetExposure()
				_ = tracker.GetGlobalExposure()
				_ = tracker.GetMarketExposure("marketA")
				_ = tracker.MaxAvailablePosition("marketA")
			}
		}()
	}

	wg.Wait()

	// If we get here without race detector complaints, concurrent access is safe
}

func TestCheckPosition_ExactlyAtLimit(t *testing.T) {
	tracker := NewPositionTracker(config.RiskConfig{
		MaxPositionPerMarket: 1000.0,
		MaxGlobalExposure:    10000.0,
	})

	// Should allow exactly at limit
	err := tracker.CheckPosition("market1", 1000.0)
	if err != nil {
		t.Errorf("should allow position exactly at limit, got %v", err)
	}

	// Record it
	tracker.RecordPosition("market1", 1000.0)

	// Should reject any additional
	err = tracker.CheckPosition("market1", 0.01)
	if err == nil {
		t.Error("should reject position exceeding limit")
	}
}
