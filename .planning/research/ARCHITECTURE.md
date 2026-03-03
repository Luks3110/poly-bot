# Architecture Research

**Domain:** High-Frequency Arbitrage Trading Bot for Blockchain Prediction Markets
**Researched:** 2026-03-03
**Confidence:** MEDIUM

## Standard Architecture

### System Overview

```
┌─────────────────────────────────────────────────────────────────────────┐
│                        External Data Sources                           │
├─────────────────────────────────────────────────────────────────────────┤
│  ┌─────────────┐    ┌─────────────┐    ┌─────────────────────────┐    │
│  │  Poly WS    │    │  Kalshi WS  │    │  Polygon RPC Client     │    │
│  │ (Gamma API) │    │   (REST)    │    │  (EIP-1559 Transactions) │    │
│  └──────┬──────┘    └──────┬──────┘    └───────────┬─────────────┘    │
│         │                  │                        │                  │
└─────────┼──────────────────┼────────────────────────┼──────────────────┘
          │                  │                        │
          ▼                  ▼                        ▼
┌─────────────────────────────────────────────────────────────────────────┐
│                     Exchange Layer (Adapters)                            │
├─────────────────────────────────────────────────────────────────────────┤
│  ┌─────────────┐    ┌─────────────┐    ┌─────────────────────────┐    │
│  │ Polymarket  │    │   Kalshi    │    │  RPC Client Pool        │    │
│  │   Client    │    │   Client    │    │  (ethclient.ConnPool)   │    │
│  │             │    │             │    │                         │    │
│  │ - Subscribe │    │ - Subscribe │    │ - BroadcastTx            │    │
│  │ - PlaceOrder│    │ - PlaceOrder│    │ - WaitForReceipt        │    │
│  │ - GetBalance│    │ - GetBalance│    │ - EstimateGas           │    │
│  └──────┬──────┘    └──────┬──────┘    └───────────┬─────────────┘    │
│         │                  │                        │                  │
└─────────┼──────────────────┼────────────────────────┼──────────────────┘
          │                  │                        │
          └──────────────────┴────────────────────────┘
                             │
                             ▼
              ┌────────────────────────────────┐
              │     tickChan (buffer: 1000)   │
              └────────────────────────────────┘
                             │
┌────────────────────────────┼────────────────────────────────────────────┐
│                    Strategy Layer                                        │
├────────────────────────────┼────────────────────────────────────────────┤
│  ┌──────────────────────┐  ┌──────────────────────┐                     │
│  │  Dutch Book Scanner  │  │ Cross-Venue Spreader │                     │
│  │                      │  │                      │                     │
│  │ - Tracks price state │  │ - Compares cross-    │                     │
│  │   per market         │  │   exchange prices    │                     │
│  │ - Detects YES/NO     │  │ - Finds inverted     │                     │
│  │   arbitrage          │  │   spreads            │                     │
│  │ - Emits oppChan      │  │ - Emits oppChan      │                     │
│  └──────────────────────┘  └──────────────────────┘                     │
│                                                                      │
└────────────────────────────┼────────────────────────────────────────────┘
                             │
                             ▼
              ┌────────────────────────────────┐
              │     oppChan (buffer: 100)     │
              └────────────────────────────────┘
                             │
┌────────────────────────────┼────────────────────────────────────────────┐
│                 Execution Layer (to be implemented)                     │
├────────────────────────────┼────────────────────────────────────────────┤
│  ┌──────────────────────────────────────────────────────────────────┐  │
│  │                   Execution Manager                               │  │
│  │                                                                  │  │
│  │  Pre-flight Checks:                                               │  │
│  │    • Circuit breaker health                                      │  │
│  │    • Position limits (per-market + global)                       │  │
│  │    • Balance availability                                        │  │
│  │                                                                  │  │
│  │  Order Management:                                               │  │
│  │    • Order construction (EIP-1559 for Polygon)                    │  │
│  │    • Parallel order submission                                   │  │
│  │    • Fill monitoring & timeout handling                          │  │
│  │    • Position reservation & reconciliation                        │  │
│  │                                                                  │  │
│  │  Risk Integration:                                               │  │
│  │    • Record latency                                              │  │
│  │    • Record success/failure                                       │  │
│  │    • Update position tracker                                      │  │
│  └──────────────────────────────────────────────────────────────────┘  │
│                                                                      │
└────────────────────────────┼────────────────────────────────────────────┘
                             │
                             ▼
              ┌────────────────────────────────┐
              │    auditChan (buffer: 10000)   │
              └────────────────────────────────┘
                             │
┌────────────────────────────┼────────────────────────────────────────────┐
│                    Risk & Safety Layer                                │
├────────────────────────────┼────────────────────────────────────────────┤
│  ┌──────────────────────┐  ┌──────────────────────┐                     │
│  │   Circuit Breaker    │  │   Position Tracker   │                     │
│  │                      │  │                      │                     │
│  │ - Latency monitoring │  │ - Per-market limits  │                     │
│  │ - Failure counting   │  │ - Global exposure    │                     │
│  │ - P&L drawdown       │  │ - Position reserve   │                     │
│  │ - Auto-trip logic    │  │ - Reallocation       │                     │
│  └──────────────────────┘  └──────────────────────┘                     │
│                                                                      │
└────────────────────────────┼────────────────────────────────────────────┘
                             │
                             ▼
┌─────────────────────────────────────────────────────────────────────────┐
│                        Audit & Monitoring                              │
├─────────────────────────────────────────────────────────────────────────┤
│  ┌──────────────────────────────────────────────────────────────────┐  │
│  │                   Audit Logger (JSONL)                            │  │
│  │                                                                  │  │
│  │  Events logged:                                                   │  │
│  │    • Market ticks (optionally, for replay)                       │  │
│  │    • Opportunities detected                                       │  │
│  │    • Executions (start, complete, partial, failed)               │  │
│  │    • Circuit breaker trips                                        │  │
│  │    • Position changes                                             │  │
│  │                                                                  │  │
│  │  Features:                                                        │  │
│  │    • Async buffered writes (flush every 100ms or 100 records)    │  │
│  │    • Daily file rotation                                          │  │
│  │    • Batch fsync for durability                                   │  │
│  └──────────────────────────────────────────────────────────────────┘  │
│                                                                      │
└─────────────────────────────────────────────────────────────────────────┘
```

### Component Responsibilities

| Component | Responsibility | Communicates With |
|-----------|---------------|-------------------|
| **Polymarket Client** | WebSocket subscription to Gamma API, CLOB order placement, balance queries | tickChan, Execution Manager |
| **Kalshi Client** | REST/WebSocket subscription, order placement, balance queries | tickChan, Execution Manager |
| **RPC Client Pool** | Polygon RPC connection management, transaction broadcast, receipt monitoring | Execution Manager (via Polymarket Client) |
| **Dutch Book Scanner** | Tracks YES/NO prices on single exchange, detects pricing inefficiencies | tickChan (in), oppChan (out) |
| **Cross-Venue Spreader** | Compares prices across exchanges, detects inverted spreads | tickChan (in), oppChan (out) |
| **Execution Manager** | Pre-flight validation, order construction, parallel submission, fill monitoring, position reconciliation | oppChan (in), Circuit Breaker, Position Tracker, Exchange Clients |
| **Circuit Breaker** | Health monitoring (latency, failures, P&L), auto-trip logic, manual control | Execution Manager, Audit Logger |
| **Position Tracker** | Position limits enforcement, exposure tracking, position reservation/release | Execution Manager, Audit Logger |
| **Audit Logger** | Async JSONL event logging, daily rotation, batch fsync | Execution Manager, Circuit Breaker, Position Tracker |

## Recommended Project Structure

```
internal/
├── domain/                    # Core types (MarketTick, Opportunity, Execution, OrderResult)
│   └── types.go
├── exchange/                  # Exchange interface + implementations
│   ├── exchange.go            # Exchange interface + OrderRequest, Balance types
│   ├── polymarket/            # Polymarket (Gamma WS + CLOB API)
│   │   ├── client.go          # WebSocket subscription + order placement
│   │   └── gamma/             # Gamma API client for historical data
│   └── kalshi/                # Kalshi (REST/WS)
│       └── client.go          # REST + WebSocket subscription + order placement
├── strategy/                  # Arbitrage detection strategies
│   ├── strategy.go            # Strategy interface + price state management
│   ├── dutchbook.go           # Single-exchange YES/NO arbitrage
│   └── crossvenue.go          # Cross-exchange spread detection
├── execution/                 # Order execution (to be completed)
│   ├── signer.go              # EVM transaction signing (Polygon)
│   ├── rpc_client.go          # Polygon RPC client pool (NEW)
│   ├── order_builder.go       # EIP-1559 order construction (NEW)
│   ├── fill_monitor.go        # Transaction receipt monitoring (NEW)
│   └── manager.go             # Execution manager with pre-flight checks
├── risk/                      # Risk management & safety
│   ├── circuit.go             # Circuit breaker (latency/failures/P&L)
│   ├── position_tracker.go    # Position limits & exposure tracking
│   └── limits.go              # Position limit configuration
├── audit/                     # Async audit logging
│   ├── logger.go              # JSONL logger with buffering
│   └── record.go              # Audit event types
├── backtest/                  # Backtesting framework
│   ├── storage.go             # Historical tick storage (JSONL)
│   ├── runner.go              # Strategy backtest execution
│   └── collector/             # Gamma API data collection
└── config/                    # Configuration loading
    └── config.go              # YAML + environment variable loading
```

### Structure Rationale

- **domain/** - Pure data types, no dependencies on other internal packages. Foundation for all data flow.
- **exchange/** - Interface abstraction enables adding new venues without changing strategies/execution.
- **strategy/** - Decouples detection logic from execution. Each strategy runs in its own goroutine.
- **execution/** - Complex layer being added. Separated into clear subcomponents (signer, RPC, order building, fill monitoring).
- **risk/** - Cross-cutting concerns used by execution manager. Independent, testable safety layer.
- **audit/** - Centralized logging to all components. Non-blocking async writes for performance.
- **backtest/** - Reuses strategy interfaces for replay testing. Isolated from live trading paths.

## Architectural Patterns

### Pattern 1: Channel-Based Pipeline

**What:** Unidirectional data flow through buffered channels connecting concurrent goroutines.

**When to use:**
- Producer-consumer relationships (e.g., WebSocket → tickChan → strategies)
- Decoupling components with different processing rates
- Backpressure handling (drop data when consumers can't keep up)

**Trade-offs:**
- Pros: Natural concurrency, built-in buffering, simple cancel propagation via context
- Cons: Channel sizing requires tuning (too small = dropped data, too large = memory pressure)

**Example:**
```go
// Exchange clients send ticks to shared channel
tickChan := make(chan domain.MarketTick, 1000)

// Strategies consume ticks and emit opportunities
oppChan := make(chan domain.Opportunity, 100)

// Execution manager processes opportunities
go dutchBookScanner.Run(ctx, tickChan, oppChan)
go crossVenueSpreader.Run(ctx, tickChan, oppChan)
go executionManager.Run(ctx, oppChan)
```

### Pattern 2: Interface-Based Abstraction

**What:** Exchange and Strategy interfaces enable polymorphic behavior and testability.

**When to use:**
- Multiple implementations of a concept (Polymarket vs Kalshi, Dutch Book vs Cross Venue)
- Need to mock for testing (e.g., mock exchange for backtesting)
- Want to decouple caller from implementation details

**Trade-offs:**
- Pros: Swappable implementations, easy testing, clear contracts
- Cons: Extra indirection, interface overhead (minimal in Go)

**Example:**
```go
type Exchange interface {
    Subscribe(ctx context.Context, markets []string, tickChan chan<- domain.MarketTick) error
    PlaceOrder(ctx context.Context, order OrderRequest) (domain.OrderResult, error)
    GetBalance(ctx context.Context) (Balance, error)
    Name() string
}

// Execution manager works with any exchange
func (m *Manager) Execute(ctx context.Context, opp domain.Opportunity, exchanges []Exchange) {
    // Order routing logic independent of exchange implementation
}
```

### Pattern 3: Guard Pattern with Pre-Flight Checks

**What:** Validate conditions before performing expensive or irreversible operations.

**When to use:**
- Resource-intensive operations (e.g., placing orders)
- Operations with side effects (e.g., position changes)
- Rate-limited APIs (avoid wasted calls)

**Trade-offs:**
- Pros: Fail fast, reduce unnecessary operations, clear error messages
- Cons: Extra checks add latency, race conditions if checks and ops aren't atomic

**Example:**
```go
func (m *Manager) Execute(ctx context.Context, opp domain.Opportunity) domain.Execution {
    // Pre-flight check 1: Circuit breaker health
    if err := m.circuit.Check(); err != nil {
        return domain.Execution{Status: "rejected", Error: err.Error()}
    }

    // Pre-flight check 2: Position limits
    if err := m.positions.CheckPosition(marketID, opp.MaxSize); err != nil {
        return domain.Execution{Status: "rejected", Error: err.Error()}
    }

    // All checks passed - proceed with actual execution
    return m.executeOrder(ctx, opp)
}
```

### Pattern 4: Circuit Breaker Pattern

**What:** Fail-fast mechanism that trips when adverse conditions are detected, stopping operations until manual reset.

**When to use:**
- Systems that should degrade gracefully under stress
- Operations with cascading failure potential
- Risk-averse trading systems

**Trade-offs:**
- Pros: Prevents runaway losses, protects against infrastructure issues, clear alerting
- Cons: False positives (tripping when shouldn't), manual reset required

**Example:**
```go
type CircuitBreaker struct {
    maxLatency time.Duration
    state      string // "healthy" or "tripped"
    // ... state tracking
}

func (cb *CircuitBreaker) RecordLatency(d time.Duration) {
    if d > cb.maxLatency {
        cb.trip("latency_spike")
    }
}

func (m *Manager) Execute(ctx context.Context, opp domain.Opportunity) domain.Execution {
    if cb.State() != "healthy" {
        return domain.Execution{Status: "rejected", Error: "circuit breaker tripped"}
    }
    // ... execution logic
}
```

### Pattern 5: RPC Client Pool with Endpoint Rotation

**What:** Multiple RPC clients with round-robin selection to distribute load and handle failures.

**When to use:**
- High-throughput blockchain interactions
- Need resilience against node failures or rate limiting
- Want to minimize single point of failure

**Trade-offs:**
- Pros: Load balancing, automatic failover, reduced single-node impact
- Cons: Connection overhead, complexity in state management (nonces)

**Example:**
```go
type RPCClientPool struct {
    clients   []*ethclient.Client
    currentIndex int
    mu        sync.Mutex
}

func (p *RPCClientPool) GetClient() *ethclient.Client {
    p.mu.Lock()
    defer p.mu.Unlock()

    client := p.clients[p.currentIndex]
    p.currentIndex = (p.currentIndex + 1) % len(p.clients)
    return client
}

func (p *RPCClientPool) BroadcastTx(ctx context.Context, tx *types.Transaction) error {
    client := p.GetClient()
    return client.SendTransaction(ctx, tx)
}
```

## Data Flow

### Request Flow: Opportunity Detection to Execution

```
[WebSocket Tick]
    ↓
[Exchange Client] → [tickChan: 1000] → [Strategy Goroutine]
                                                   ↓
                                            [Price State Update]
                                                   ↓
                                        [Arbitrage Condition Met?]
                                              /           \
                                           NO             YES
                                            |               |
                                          Discard         ↓
                                                       [oppChan: 100]
                                                              ↓
                                                   [Execution Manager]
                                                              ↓
                                                 ┌─────────────────┐
                                                 │ Pre-flight:     │
                                                 │ • CB Health     │
                                                 │ • Pos Limits    │
                                                 └────────┬────────┘
                                                          ↓
                                                [All Checks Pass?]
                                                     /        \
                                                   NO          YES
                                                    │            │
                                                 Reject        ↓
                                                              ┌─────────────────┐
                                                              │ Parallel Orders │
                                                              │ • Build EIP-1559│
                                                              │ • Sign Tx       │
                                                              │ • Broadcast     │
                                                              └────────┬────────┘
                                                                       ↓
                                                              [Fill Monitoring]
                                                                       ↓
                                                        ┌─────────────────────┐
                                                        │ Success / Partial /  │
                                                        │ Failed Reconciliation│
                                                        └─────────┬───────────┘
                                                                  ↓
                                                          [Position Update & P&L]
                                                                  ↓
                                                          [Latency/Failure Record]
                                                                  ↓
                                                              [auditChan: 10000]
```

### State Management: Concurrent Price Tracking

```
[MarketTick from tickChan]
    ↓
[Strategy receives tick]
    ↓
[marketState.update(outcome, tick)]  ← sync.RWMutex for thread-safe updates
    ↓
[Dutch Book Scanner checks both outcomes]
    ↓
[marketState.getYes()]  ← RLock for concurrent reads
[marketState.getNo()]   ← RLock for concurrent reads
    ↓
[Arbitrage condition: P_YES + P_NO < 1]
    ↓
[trySend(ctx, oppChan, opp)]  ← Non-blocking, drops if full
```

### Transaction Flow: Polygon RPC Integration

```
[Execution Manager receives opportunity]
    ↓
[Order Construction]
    ↓
    ├── Build EIP-1559 transaction (ChainID, To, Value, Data)
    ├── EstimateGas via RPC
    ├── Calculate maxPriorityFeePerGas / maxFeePerGas
    └── Set appropriate nonce (account pending tx count)
    ↓
[Signing]
    ↓
    └── Signer.SignDynamicFeeTx(tx, chainID)  ← ECDSA signing with private key
    ↓
[Broadcast]
    ↓
    └── RPCClientPool.BroadcastTx(ctx, signedTx)  ← eth_sendRawTransaction
    ↓
[Fill Monitoring]
    ↓
    ├── Poll eth_getTransactionReceipt with timeout
    ├── Check status (success/failure)
    ├── Decode logs for order ID (if applicable)
    └── Return OrderResult with fill details
    ↓
[Error Handling]
    ↓
    ├── Nonce too low → replace with higher gas
    ├── Insufficient funds → check balance
    ├── Network timeout → retry with backup RPC endpoint
    └── Other errors → record failure, potentially trip circuit breaker
```

## Scaling Considerations

| Scale | Architecture Adjustments |
|-------|--------------------------|
| 0-1k markets (current) | Single goroutine per exchange, single RPC client, in-memory state is sufficient |
| 1k-10k markets | Multiple exchange goroutines with market partitioning, RPC client pool with 3-5 endpoints, consider sharding orderbook state by market ID |
| 10k+ markets | Dedicated price update service with pub/sub, separate order execution service, database-backed orderbook state for persistence, consider specialized HFT infrastructure (kernel bypass, colocation) |

### Scaling Priorities

1. **First bottleneck:** RPC client saturation. Polygon RPC calls for every transaction broadcast and receipt poll will hit rate limits. Solution: RPC client pool with endpoint rotation and request batching.

2. **Second bottleneck:** Orderbook memory. Storing full orderbook state for thousands of markets consumes significant RAM. Solution: Store only top-of-book (best bid/ask) in memory, use database for historical depth.

3. **Third bottleneck:** Fill monitoring latency. Polling for receipts is slow under load. Solution: Use WebSocket subscriptions (eth_subscribe) for transaction confirmations, fallback to polling if WS fails.

## Anti-Patterns

### Anti-Pattern 1: Synchronous RPC Calls in Hot Path

**What people do:** Making synchronous RPC calls (e.g., `eth_estimateGas`, `eth_getBalance`) directly in the execution loop without buffering or pooling.

**Why it's wrong:** RPC calls add 100-500ms latency per call, blocking the execution pipeline. Multiple calls compound and create significant delays, causing missed opportunities.

**Do this instead:**
- Use connection pooling to distribute load
- Cache expensive responses (e.g., gas price estimates) with short TTL
- Use async/non-blocking patterns with timeouts
- Pre-fetch data when possible (e.g., balance during startup)

### Anti-Pattern 2: Blocking Channel Writes

**What people do:** Using unbuffered channels or blocking writes on `tickChan` when the consumer (strategies) can't keep up.

**Why it's wrong:** If the strategy goroutine is slow processing ticks, the exchange client goroutine blocks on channel writes, missing WebSocket messages and causing backpressure all the way to the exchange.

**Do this instead:**
- Use buffered channels with appropriate sizes (tickChan: 1000, oppChan: 100, auditChan: 10000)
- Use non-blocking sends with `select default:` to drop data when consumers can't keep up
- Implement circuit breaker to stop consuming when system is overloaded

### Anti-Pattern 3: Manual Nonce Management Without State

**What people do:** Tracking nonces manually in local memory without accounting for pending transactions, leading to stuck or replaced transactions.

**Why it's wrong:** When transactions fail or get stuck, the local nonce counter drifts from the actual on-chain nonce, causing subsequent transactions to be rejected.

**Do this instead:**
- Query `eth_getTransactionCount` before sending each transaction (adds latency but accurate)
- Or, maintain local nonce counter with proper error handling and recovery logic
- Use nonce manager with `eth_pendingTransactions` to detect stuck transactions

### Anti-Pattern 4: Ignoring Gas Price Dynamics

**What people do:** Using fixed gas prices or outdated `eth_gasPrice` estimates for EIP-1559 transactions.

**Why it's wrong:** Network congestion causes transactions to sit in pending pool indefinitely, leading to missed fills or stale opportunities. Overpaying gas eats into arbitrage profits.

**Do this instead:**
- Use EIP-1559 dynamic fee calculation with `maxPriorityFeePerGas` and `maxFeePerGas`
- Poll `eth_feeHistory` to estimate appropriate fees based on recent blocks
- Implement gas price escalation for urgent transactions
- Track actual gas paid vs. estimated to refine future estimates

### Anti-Pattern 5: Position Reservation Without Reconciliation

**What people do:** Reserving position size in the tracker but not properly releasing on partial fills or failures.

**Why it's wrong:** Position tracker overestimates exposure, preventing valid trades. Partial fills create orphaned allocations that never release.

**Do this instead:**
- Use two-phase commit: reserve pre-execution, reconcile post-execution based on actual fills
- Implement timeout-based release for stuck orders
- Track reserved vs. actual positions separately
- Emit audit events for every position change to enable manual recovery

### Anti-Pattern 6: Tight Coupling Between Execution and Exchange

**What people do:** Hardcoding exchange-specific logic in the execution manager (e.g., calling `eth_sendRawTransaction` directly for Polygon).

**Why it's wrong:** Violates interface abstraction, makes testing difficult, prevents adding new exchanges without rewriting execution logic.

**Do this instead:**
- Keep exchange-specific logic in the `exchange` package
- Use the `Exchange` interface for all interactions in execution manager
- Exchange clients handle their own RPC/API calls internally
- Execution manager remains venue-agnostic

## Integration Points

### External Services

| Service | Integration Pattern | Notes |
|---------|---------------------|-------|
| **Polymarket Gamma API** | WebSocket for real-time orderbook, MessagePack binary protocol | Need to parse orderbook updates and emit ticks |
| **Polymarket CLOB API** | REST HTTP POST for order placement | Returns order ID, separate fill monitoring via WebSocket |
| **Polygon RPC** | JSON-RPC over HTTPS via ethclient | Use client pool with endpoint rotation, EIP-1559 transactions |
| **Kalshi API** | REST + WebSocket | Similar pattern to Polymarket, different auth scheme |
| **Polygon Mainnet** | Transaction broadcast via RPC | Chain ID 137, gas ~30-100 gwei typical |

### Internal Boundaries

| Boundary | Communication | Notes |
|----------|---------------|-------|
| **Exchange → tickChan** | Unidirectional (exchanges write, strategies read) | Buffered (1000), non-blocking writes in strategies |
| **Strategy → oppChan** | Unidirectional (strategies write, execution reads) | Buffered (100), execution manager is sole consumer |
| **Execution → Exchange** | Bidirectional (PlaceOrder, GetBalance) | Synchronous RPC calls with context timeouts |
| **Execution → Circuit Breaker** | Unidirectional (exec checks, records outcomes) | Read-only checks, no mutation by execution |
| **Execution → Position Tracker** | Bidirectional (CheckPosition, AddPosition) | Reserve on pre-flight, update on fill reconciliation |
| **All → Audit Logger** | Unidirectional async (fire-and-forget) | Buffered (10000), non-blocking, batch fsync |

### Polygon RPC Integration Architecture

```
┌─────────────────────────────────────────────────────────────────────┐
│                     Polygon RPC Client Pool                         │
├─────────────────────────────────────────────────────────────────────┤
│  ┌───────────────────────────────────────────────────────────────┐  │
│  │  Pool Management (NEW - to be implemented)                    │  │
│  │                                                               │  │
│  │  - Multiple ethclient.Client instances (3-5 recommended)      │  │
│  │  - Round-robin or health-based selection                      │  │
│  │  - Automatic failover on RPC errors                          │  │
│  │  - Endpoint rotation:                                         │  │
│  │    • https://polygon-rpc.com (primary)                      │  │
│  │    • Alchemy/Infura endpoints (backup)                       │  │
│  │    • Self-hosted node if needed                               │  │
│  └───────────────────────────────────────────────────────────────┘  │
│                                                                     │
│  ┌───────────────────────────────────────────────────────────────┐  │
│  │  RPC Methods Used (NEW - to be implemented)                  │  │
│  │                                                               │  │
│  │  - eth_estimateGas: Calculate gas limit for orders            │  │
│  │  - eth_gasPrice: Legacy gas price (for fallback)             │  │
│  │  - eth_feeHistory: EIP-1559 fee history for dynamic fees     │  │
│  │  - eth_getTransactionCount: Get nonce for account            │  │
│  │  - eth_sendRawTransaction: Broadcast signed tx                │  │
│  │  - eth_getTransactionReceipt: Poll for confirmations           │  │
│  │  - eth_call: Simulate contract calls (optional)              │  │
│  └───────────────────────────────────────────────────────────────┘  │
│                                                                     │
│  ┌───────────────────────────────────────────────────────────────┐  │
│  │  Transaction Lifecycle (NEW - to be implemented)              │  │
│  │                                                               │  │
│  │  1. Build EIP-1559 tx (ChainID, To, Value, Data)             │  │
│  │  2. Estimate gas limit via RPC                                │  │
│  │  3. Calculate fees from eth_feeHistory                       │  │
│  │  4. Get nonce from eth_getTransactionCount                  │  │
│  │  5. Sign with Signer.SignDynamicFeeTx()                      │  │
│  │  6. Broadcast via eth_sendRawTransaction                     │  │
│  │  7. Monitor via eth_getTransactionReceipt with timeout       │  │
│  │  8. Handle errors (nonce, gas, network)                     │  │
│  └───────────────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────────────┘
```

### Orderbook Management Integration

```
┌─────────────────────────────────────────────────────────────────────┐
│                     Orderbook Architecture (Existing)                │
├─────────────────────────────────────────────────────────────────────┤
│  Polymarket Client already has orderbook structures:                │
│                                                                     │
│  type Orderbook struct {                                            │
│      YES  *LimitSide  ← Best bid/ask for YES outcome                │
│      NO   *LimitSide  ← Best bid/ask for NO outcome                 │
│      mu   sync.RWMutex ← Thread-safe access                          │
│  }                                                                  │
│                                                                     │
│  LimitSide contains:                                                │
│      - BestBid, BestAsk (PriceSize)                                 │
│      - Orders []Order (full depth if needed)                        │
│                                                                     │
│  Integration Flow:                                                  │
│  1. Gamma WebSocket sends MessagePack orderbook updates             │
│  2. Client parses and updates Orderbook state                      │
│  3. Extract best bid/ask for each outcome                          │
│  4. Emit MarketTick to tickChan                                    │
│  5. Strategies consume ticks for arbitrage detection                │
│                                                                     │
│  Missing:                                                           │
│  - Orderbook snapshot persistence for backtesting                  │
│  - Depth tracking beyond top-of-book (if needed for larger sizes)  │
│  - Orderbook reconstruction after disconnect                       │
└─────────────────────────────────────────────────────────────────────┘
```

## Build Order Implications

### Recommended Build Order (Based on Dependencies)

1. **RPC Client Pool** (NEW - highest priority)
   - Why: Foundation for all Polygon interactions
   - Dependencies: go-ethereum/ethclient, config
   - Components: `internal/execution/rpc_client.go`

2. **Order Builder** (NEW - depends on #1)
   - Why: Transaction construction before broadcast
   - Dependencies: RPC Client Pool, Signer (existing)
   - Components: `internal/execution/order_builder.go`

3. **Fill Monitor** (NEW - depends on #1)
   - Why: Transaction confirmation tracking
   - Dependencies: RPC Client Pool, config
   - Components: `internal/execution/fill_monitor.go`

4. **Execution Manager Completion** (depends on #1, #2, #3)
   - Why: Orchestrates order placement and fill monitoring
   - Dependencies: Order Builder, Fill Monitor, Circuit Breaker (existing), Position Tracker (existing)
   - Components: Extend `internal/execution/manager.go`

5. **Polymarket Client Enhancement** (depends on #1)
   - Why: Integrate RPC client for on-chain order placement
   - Dependencies: RPC Client Pool, Signer
   - Components: Modify `internal/exchange/polymarket/client.go`

6. **Kalshi Client Integration** (lower priority, depends on #4)
   - Why: Cross-venue arbitrage requires both exchanges
   - Dependencies: Execution Manager
   - Components: Complete `internal/exchange/kalshi/client.go`

### Dependency Graph

```
RPC Client Pool (NEW)
    ├─► Order Builder (NEW)
    ├─► Fill Monitor (NEW)
    └─► Polymarket Client (enhancement)
        └─► Execution Manager
            ├─► Order Builder
            ├─► Fill Monitor
            ├─► Circuit Breaker (existing)
            └─► Position Tracker (existing)
                └─► Kalshi Client (future)
```

### Integration Risks by Phase

| Phase | Risk | Mitigation |
|-------|------|------------|
| RPC Client Pool | Endpoint rate limiting | Pool size 3-5, health checks, automatic rotation |
| Order Builder | Gas estimation accuracy | Use eth_feeHistory, implement fallback, monitor actual vs estimated |
| Fill Monitor | Stuck transactions, timeout handling | Configurable timeouts, retry logic, circuit breaker integration |
| Execution Manager | Position reservation drift | Two-phase commit, timeout-based release, audit logging for manual recovery |
| Polymarket Client | CLOB API + RPC dual path confusion | Clear separation: CLOB for orders, RPC for settlement, document flow |

## Sources

- [Botvana - Rust-based High-Performance Trading Bot Framework](https://github.com/botvana/botvana) (LOW confidence - WebSearch only, not verified with official docs)
- [High-Frequency Trading Core Theory](https://m.blog.csdn.net/gitblog_00514/article/details/154157097) (MEDIUM - WebSearch verified with multiple Chinese sources)
- [Go-Ethereum交易池终极指南：从Pending到Mined的完整处理流程解析](https://m.blog.csdn.net/gitblog_00514/article/details/154157097) (MEDIUM - Chinese source with comprehensive transaction pool details)
- [Web3后端 | DApp开发】高并发服务设计（连接池、异步处理、限流熔断）](https://m.blog.csdn.net/gitblog_00514/article/details/154157097) (MEDIUM - Contains Go code examples for RPC connection pooling)
- [以太坊RPC接口与Go语言的深度结合，构建高效区块链交互应用](https://m.blog.csdn.net/gitblog_00514/article/details/154157097) (MEDIUM - Go-specific RPC integration patterns)
- [Polygon RPC Documentation](https://docs.polygon.technology/tools/rpc/) (HIGH - Official Polygon docs)
- [Ethereum JSON-RPC Specification](https://eth.wiki/json-rpc/API) (HIGH - Official Ethereum docs)
- [EIP-1559: Fee Market Change for ETH 1.0 Chain](https://eips.ethereum.org/EIPS/eip-1559) (HIGH - Official EIP)
- [go-ethereum Documentation](https://geth.ethereum.org/docs/) (HIGH - Official go-ethereum docs)

---
*Architecture research for: High-Frequency Arbitrage Trading Bot for Blockchain Prediction Markets*
*Researched: 2026-03-03*
