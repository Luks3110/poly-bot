# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Poly-bot is a high-performance arbitrage engine for prediction markets that exploits price discrepancies between Polymarket (on-chain/Polygon) and Kalshi (centralized exchange). It uses two parallel detection strategies: Dutch Book Scanner (single-exchange) and Cross-Venue Spreader (multi-exchange).

## Build & Test Commands

```bash
# Build all packages
go build ./...

# Run all tests
go test ./...

# Run tests with verbose output
go test ./... -v

# Run tests for a specific package
go test ./internal/domain -v

# Run tests with race detector (important for concurrent code)
go test -race ./...

# Run tests with coverage
go test -cover ./...
```

## Architecture

### Data Flow

```
Polymarket WS ──┐
                ├──► tickChan (1000) ──► Dutch Book Scanner ──┐
Kalshi WS ──────┘                   └──► Cross-Venue Spreader ─┴──► oppChan (100) ──► Execution Manager ──► auditChan (10000) ──► Audit Writer
```

### Package Structure

- **internal/domain/** - Core types: `MarketTick`, `MarketPair`, `Opportunity`, `Execution`, `OrderResult`
- **internal/config/** - Configuration loading with functional options pattern; sources from YAML files + environment variables
- **internal/exchange/** - `Exchange` interface + stubs for Polymarket (Gamma WebSocket) and Kalshi (REST/WS)
- **internal/strategy/** - `Strategy` interface + implementations: `DutchBookScanner`, `CrossVenueSpreader`
- **internal/execution/** - EVM transaction signing (`Signer`); execution manager not yet implemented
- **internal/risk/** - Position tracking (`PositionTracker`) and circuit breaker (latency/failures/drawdown)
- **internal/audit/** - Async JSONL audit logging with daily file rotation and batch fsync

### Key Interfaces

```go
// Exchange client abstraction
type Exchange interface {
    Subscribe(ctx context.Context, markets []string, tickChan chan<- domain.MarketTick) error
    PlaceOrder(ctx context.Context, order OrderRequest) (domain.OrderResult, error)
    GetBalance(ctx context.Context) (Balance, error)
    Name() string
}

// Strategy detection abstraction
type Strategy interface {
    Run(ctx context.Context, tickChan <-chan domain.MarketTick, oppChan chan<- domain.Opportunity)
    Name() string
}
```

### Configuration

Load order: hardcoded defaults → `config/config.yaml` → `config/watchlist.yaml` → environment variables (credentials only)

Environment variables for sensitive data:
- `POLY_PRIVATE_KEY` - Polygon wallet private key (hex)
- `POLY_RPC_URL` - Polygon RPC endpoint
- `KALSHI_API_KEY` / `KALSHI_API_SECRET`

### Concurrency Patterns

- Channel-based data flow between components
- Each exchange/strategy runs in its own goroutine
- `sync.RWMutex` for read-heavy shared state (price tracking)
- `sync.Mutex` for write-heavy state (audit buffer)
- `context.Context` for cancellation propagation
- `sync.WaitGroup` for graceful shutdown

### Security Notes

The `internal/execution/signer.go` package handles private keys with strict rules:
- Keys are never logged, serialized, or returned via getters
- Generic error messages prevent leaking internal state
- EIP-155 replay protection and EIP-1559 dynamic fees for Polygon

## Key Defaults

| Parameter | Value |
|-----------|-------|
| Min spread | 3.5% |
| Per-market limit | $1,000 |
| Global exposure | $10,000 |
| Session loss limit | $500 |
| Circuit breaker latency | >200ms |
| Consecutive failures | 3 |
| Polymarket confirm timeout | 30s |
| Kalshi confirm timeout | 5s |

## Current Status

Core infrastructure is complete. Exchange clients are stubs awaiting real API integration. Entry point (`cmd/loki-arb/main.go`) and execution manager (`internal/execution/manager.go`) are not yet implemented.
