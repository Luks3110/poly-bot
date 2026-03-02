# Architecture

**Analysis Date:** 2026-03-02

## Pattern Overview

**Overall:** Concurrent event-driven architecture with CQRS-style separation

**Key Characteristics:**
- Goroutine-per-component parallel processing
- Channel-based data flow with bounded buffers
- Clean separation between data ingestion, detection, and execution
- Interface-driven design for testability and extensibility
- Circuit breaker and risk management as cross-cutting concerns

## Layers

**Domain Layer (`internal/domain/`):**
- Purpose: Core business types and invariants
- Location: `/home/lucas/projects/personal/poly-bot/internal/domain/types.go`
- Contains: `MarketTick`, `MarketPair`, `Opportunity`, `Execution`, `OrderResult`
- Depends on: Standard library only
- Used by: All other layers

**Configuration Layer (`internal/config/`):**
- Purpose: Externalized configuration with functional options
- Location: `/home/lucas/projects/personal/poly-bot/internal/config/config.go`
- Contains: `Config`, `RiskConfig`, `Credentials`
- Depends on: Domain types, YAML parsing
- Used by: Entry point and all runtime components

**Exchange Layer (`internal/exchange/`):**
- Purpose: Abstraction over external exchange APIs
- Location: `/home/lucas/projects/personal/poly-bot/internal/exchange/`
- Contains: `Exchange` interface, `OrderRequest`, `Balance`
- Depends on: Domain types
- Used by: Entry point for data ingestion

**Strategy Layer (`internal/strategy/`):**
- Purpose: Arbitrage detection algorithms
- Location: `/home/lucas/projects/personal/poly-bot/internal/strategy/`
- Contains: `Strategy` interface, price state tracking
- Depends on: Domain types, sync primitives
- Used by: Entry point for opportunity detection

**Risk Layer (`internal/risk/`):**
- Purpose: Position tracking and circuit breaking
- Location: `/home/lucas/projects/personal/poly-bot/internal/risk/`
- Contains: `PositionTracker`, `CircuitBreaker`
- Depends on: Domain types, audit logging
- Used by: Execution manager

**Execution Layer (`internal/execution/`):**
- Purpose: Order placement and transaction signing
- Location: `/home/lucas/projects/personal/poly-bot/internal/execution/`
- Contains: `Manager`, `Signer`
- Depends on: Domain types, risk management
- Used by: Entry point for trade execution

**Audit Layer (`internal/audit/`):**
- Purpose: Async logging with performance batching
- Location: `/home/lucas/projects/personal/poly-bot/internal/audit/`
- Contains: Async JSONL writer
- Depends on: Standard library
- Used by: All components for observability

## Data Flow

**Main Data Pipeline:**

```
Polymarket WS ──┐
                ├──► tickChan (1000) ──► Dutch Book Scanner ──┐
Kalshi WS ──────┘                   └──► Cross-Venue Spreader ─┴──► oppChan (100) ──► Execution Manager ──► auditChan (10000) ──► Audit Writer
```

**Detailed Flow:**

1. **Data Ingestion**: Exchange clients subscribe to WebSocket feeds and emit `MarketTick` objects on `tickChan`
2. **Fan-out**: Single tick channel fans out to multiple strategy channels (non-blocking drop on full)
3. **Detection**: Strategies consume ticks and emit `Opportunity` objects on `oppChan` when profitable spreads detected
4. **Execution**: Execution manager evaluates opportunities against risk constraints and places orders
5. **Audit**: All operations logged asynchronously to JSONL files with daily rotation

**State Management:**
- Price tracking uses `sync.RWMutex` for read-heavy concurrent access
- Audit buffer uses `sync.Mutex` for write-heavy batching
- Context propagation for graceful shutdown across all goroutines

## Key Abstractions

**Exchange Interface:**
```go
type Exchange interface {
    Subscribe(ctx context.Context, markets []string, tickChan chan<- domain.MarketTick) error
    PlaceOrder(ctx context.Context, order OrderRequest) (domain.OrderResult, error)
    GetBalance(ctx context.Context) (Balance, error)
    Name() string
}
```
- Purpose: Abstracts different exchange APIs
- Examples: `polymarket.Client`, `kalshi.Client`
- Pattern: Interface with common error types

**Strategy Interface:**
```go
type Strategy interface {
    Run(ctx context.Context, tickChan <-chan domain.MarketTick, oppChan chan<- domain.Opportunity)
    Name() string
}
```
- Purpose: Decouples detection algorithms from data flow
- Examples: `DutchBookScanner`, `CrossVenueSpreader`
- Pattern: Consumer-producer with bounded channels

**Domain Types:**
- Purpose: Immutable business objects with validation
- Examples: `MarketTick.IsValid()`, `Opportunity.SpreadPercent()`
- Pattern: Rich domain objects with business invariants

## Entry Points

**Main Engine (`cmd/loki-arb/main.go`):**
- Location: `/home/lucas/projects/personal/poly-bot/cmd/loki-arb/main.go`
- Triggers: CLI command with config/watchlist paths
- Responsibilities: Wire all components, manage goroutines, handle graceful shutdown
- Dependencies: All internal packages

**Backtest CLI (`cmd/backtest/main.go`):**
- Location: `/home/lucas/projects/personal/poly-bot/cmd/backtest/`
- Triggers: CLI commands for data collection and simulation
- Responsibilities: Historical data replay and strategy validation
- Dependencies: Exchange clients, strategies, storage

**Archive Analyzer (`cmd/archive-analyzer/`):**
- Location: `/home/lucas/projects/personal/poly-bot/cmd/archive-analyzer/`
- Triggers: CLI commands for historical data analysis
- Responsibilities: Process collected tick data for insights
- Dependencies: Storage layer, data processing utilities

## Error Handling

**Strategy:** Return errors on operations, drop data on channel full
- Exchange connection errors trigger circuit breaker
- Strategy detection failures are logged but don't halt processing
- Execution failures are recorded and retried based on circuit state

**Patterns:**
- `sync.WaitGroup` for graceful shutdown coordination
- Context cancellation for stopping long-running operations
- Bounded channels prevent memory exhaustion on backpressure
- Circuit breaker prevents cascade failures

## Cross-Cutting Concerns

**Logging:** Async JSONL audit logging with batched writes
- Location: `/home/lucas/projects/personal/poly-bot/internal/audit/`
- Pattern: Non-blocking writes with configurable batching
- Rotation: Daily file creation with timestamp naming

**Validation:** Domain type validation at boundaries
- Market ticks validated before processing
- Order requests validated before execution
- Configuration validation at startup

**Authentication:** Environment-based credential management
- Location: `internal/config/Credentials`
- Pattern: Never logged or serialized
- Validation: Checked during configuration loading

---

*Architecture analysis: 2026-03-02*