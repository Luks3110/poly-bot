// Package risk provides risk management for the arbitrage engine.
// It includes position tracking with per-market and global limits,
// and a circuit breaker for protecting against adverse conditions.
package risk

import (
	"errors"
	"fmt"
	"sync"

	"github.com/frn-lucas/poly-bot/internal/config"
)

// Error types for position limit violations.
var (
	ErrMarketLimitExceeded = errors.New("market position limit exceeded")
	ErrGlobalLimitExceeded = errors.New("global exposure limit exceeded")
)

// PositionTracker tracks positions per market and enforces limits.
// All operations are thread-safe using sync.RWMutex.
type PositionTracker struct {
	mu sync.RWMutex

	// positions maps marketID to current position size (absolute value)
	positions map[string]float64

	// Configuration limits
	maxPositionPerMarket float64
	maxGlobalExposure    float64
}

// NewPositionTracker creates a new PositionTracker with limits from config.
func NewPositionTracker(cfg config.RiskConfig) *PositionTracker {
	return &PositionTracker{
		positions:            make(map[string]float64),
		maxPositionPerMarket: cfg.MaxPositionPerMarket,
		maxGlobalExposure:    cfg.MaxGlobalExposure,
	}
}

// CheckPosition validates whether a position change would violate limits.
// Returns nil if the position is allowed, or an error describing the violation.
// The size parameter represents the additional position to be added (positive value).
func (p *PositionTracker) CheckPosition(marketID string, size float64) error {
	if size < 0 {
		// Negative size is invalid - use absolute values
		size = -size
	}

	p.mu.RLock()
	defer p.mu.RUnlock()

	// Check per-market limit
	currentMarketPos := p.positions[marketID]
	newMarketPos := currentMarketPos + size
	if newMarketPos > p.maxPositionPerMarket {
		return fmt.Errorf("%w: market=%s current=%.2f proposed=%.2f limit=%.2f",
			ErrMarketLimitExceeded, marketID, currentMarketPos, newMarketPos, p.maxPositionPerMarket)
	}

	// Check global limit
	globalExposure := p.computeGlobalExposure()
	newGlobalExposure := globalExposure + size
	if newGlobalExposure > p.maxGlobalExposure {
		return fmt.Errorf("%w: current=%.2f proposed=%.2f limit=%.2f",
			ErrGlobalLimitExceeded, globalExposure, newGlobalExposure, p.maxGlobalExposure)
	}

	return nil
}

// RecordPosition updates the position for a market.
// The size parameter is the new absolute position size for the market.
func (p *PositionTracker) RecordPosition(marketID string, size float64) {
	if size < 0 {
		size = -size
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if size == 0 {
		delete(p.positions, marketID)
	} else {
		p.positions[marketID] = size
	}
}

// AddPosition adds to the current position for a market.
// The delta parameter is the change in position (positive to increase, negative to decrease).
func (p *PositionTracker) AddPosition(marketID string, delta float64) {
	p.mu.Lock()
	defer p.mu.Unlock()

	newPos := p.positions[marketID] + delta
	if newPos <= 0 {
		delete(p.positions, marketID)
	} else {
		p.positions[marketID] = newPos
	}
}

// GetExposure returns a snapshot of all current positions.
// The returned map is a copy and safe to modify.
func (p *PositionTracker) GetExposure() map[string]float64 {
	p.mu.RLock()
	defer p.mu.RUnlock()

	result := make(map[string]float64, len(p.positions))
	for k, v := range p.positions {
		result[k] = v
	}
	return result
}

// GetGlobalExposure returns the total exposure across all markets.
func (p *PositionTracker) GetGlobalExposure() float64 {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.computeGlobalExposure()
}

// GetMarketExposure returns the current position for a specific market.
func (p *PositionTracker) GetMarketExposure(marketID string) float64 {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.positions[marketID]
}

// computeGlobalExposure calculates total exposure. Caller must hold at least RLock.
func (p *PositionTracker) computeGlobalExposure() float64 {
	var total float64
	for _, pos := range p.positions {
		total += pos
	}
	return total
}

// Reset clears all positions. Primarily for testing.
func (p *PositionTracker) Reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.positions = make(map[string]float64)
}

// MaxAvailablePosition returns the maximum additional position allowed for a market,
// considering both per-market and global limits.
func (p *PositionTracker) MaxAvailablePosition(marketID string) float64 {
	p.mu.RLock()
	defer p.mu.RUnlock()

	// Space available in per-market limit
	currentMarketPos := p.positions[marketID]
	marketAvailable := p.maxPositionPerMarket - currentMarketPos

	// Space available in global limit
	globalExposure := p.computeGlobalExposure()
	globalAvailable := p.maxGlobalExposure - globalExposure

	// Return the smaller of the two
	if marketAvailable < globalAvailable {
		return marketAvailable
	}
	return globalAvailable
}
