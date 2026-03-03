# Roadmap: Poly-Bot High-Frequency Arbitrage Engine

## Overview

This roadmap transforms poly-bot from a codebase with foundational components into a production arbitrage engine capable of executing profitable trades within 100-300ms windows. The journey progresses through five phases: establishing Polygon RPC infrastructure for transaction management, integrating real-time Gamma WebSocket orderbook data, building execution manager with safety checks, adding concurrent execution refinements, and optionally integrating Kalshi for cross-venue arbitrage. Each phase delivers verifiable capabilities that build incrementally toward the goal of profitable, low-latency arbitrage on prediction markets.

## Phases

**Phase Numbering:**
- Integer phases (1, 2, 3, 4, 5): Planned milestone work
- Decimal phases (e.g., 2.1): Urgent insertions (marked with INSERTED)

### Phase 1: Polygon RPC Foundation

**Goal**: System can broadcast EIP-1559 transactions to Polygon, monitor confirmations, query USDC balances, and handle RPC errors with pooling and failover

**Depends on**: Nothing (first phase)

**Requirements**: REQ-1.1, REQ-1.2, REQ-1.3, REQ-1.4, REQ-1.5, REQ-1.6

**Success Criteria** (what must be TRUE):
   1. Polygon RPC client pool with 3-5 endpoints automatically rotates on failures and maintains health status with p95 rotation latency <500ms
   2. EIP-1559 transactions are constructed with dynamic gas fees from `eth_feeHistory` and broadcast via `eth_sendRawTransaction`
   3. USDC balance queries return accurate data with 5-second cache and invalidate on new block events
   4. Transaction receipts are monitored with 30-second timeout, logging status, gas used, and block number
   5. RPC errors are classified (network, timeout, rate limit, invalid nonce, insufficient funds) with appropriate retry logic
   6. RPC call latency (end-to-end from tick receipt to order confirmation) <100ms p95

**Active Items from PROJECT.md**:
- Direct Polygon RPC connection (bypass CLOB API middleware)
- Polygon transaction construction and signing for limit orders
- Transaction broadcast to Polygon blockchain
- Transaction confirmation monitoring
- USDC balance query via Polygon RPC

**Blockers**:
- Production RPC provider selection requires pricing/latency validation (OnFinality vs Chainstack vs dRPC) - add during planning before provider commitment

**Dependencies**:
- Internal: None (foundational phase)
- External: go-ethereum v1.15.10+, Polygon RPC endpoints (OnFinality/Chainstack/dRPC), USDC contract on Polygon

**Plans**: TBD (to be determined during planning)

### Phase 2: Real-Time Orderbook Integration

**Goal**: System parses Gamma WebSocket MessagePack messages, maintains local orderbook state, and emits MarketTick events for strategies

**Depends on**: Phase 1 (RPC infrastructure not directly required for orderbook, but needed for later phases)

**Requirements**: REQ-2.1, REQ-2.2, REQ-2.3, REQ-2.4, REQ-2.5, REQ-2.6

**Success Criteria** (what must be TRUE):
   1. Gamma WebSocket connection parses MessagePack binary messages (heartbeat, orderbook_update, snapshot, trade) and validates timestamps
   2. Local orderbook state is maintained per market with incremental updates, sorted bid/ask levels, and gap detection triggering snapshot requests
   3. Orderbook snapshots are requested on startup, sequence numbers tracked, and gaps trigger recovery
   4. MarketTick events are emitted to tickChan with best bid/ask prices, quantities, spread percentage, using non-blocking writes
   5. Dutch Book Scanner and Cross-Venue Spreader detect opportunities from real orderbook data with spread >3.5%

**Active Items from PROJECT.md**:
- Real-time orderbook parsing from Gamma WebSocket
- Market metadata query via Gamma API

**Blockers**:
- Gamma API MessagePack protocol not confirmed by research (HIGH research flag)
- Gamma API rate limits unknown (may need verification during planning)

**Dependencies**:
- Internal: Phase 1 (for later transaction execution)
- External: Gamma WebSocket API, vmihailenco/msgpack/v5, golang.org/x/net/websocket

**Plans**: TBD (to be determined during planning)

### Phase 3: Execution Manager

**Goal**: System executes opportunities with pre-flight safety checks (circuit breaker, position limits, balance), submits orders to Polymarket CLOB API, and wires all components in main.go

**Depends on**: Phase 1 (RPC infrastructure for transaction broadcast), Phase 2 (orderbook data for opportunities)

**Requirements**: REQ-3.1, REQ-3.2, REQ-3.3, REQ-3.4, REQ-3.5, REQ-3.6

**Success Criteria** (what must be TRUE):
   1. Pre-flight checks validate circuit breaker health (latency <200ms, failures <3, drawdown <$500), position limits (per-market <$1,000, global <$10,000), and USDC balance before order placement
   2. Orders are submitted to Polymarket CLOB API with signing, client order IDs, and exponential backoff on failures
   3. Position reservation occurs before execution, reconciles after fill detection, with 60-second timeout and orphaned reservation cleanup
   4. Latency is measured at each stage (opportunity → pre-flight → construction → API → fill) with p50/p95/p99 aggregation and circuit breaker trip on latency >500ms
   5. Execution manager integrates with Circuit Breaker and Position Tracker for safety enforcement, and cmd/loki-arb/main.go wires all components with graceful shutdown

**Active Items from PROJECT.md**:
- Execution manager for order lifecycle management
- Entry point (cmd/loki-arb/main.go) integration
- Latency metrics and monitoring

**Blockers**:
- None identified

**Dependencies**:
- Internal: Phase 1 (RPC), Phase 2 (orderbook)
- External: Polymarket CLOB API

**Plans**: TBD (to be determined during planning)

### Phase 4: Concurrent Execution & Fill Detection

**Goal**: System submits orders in parallel, detects fills via transaction receipts, executes hedge orders on partial fills, and cancels stale orders

**Depends on**: Phase 1 (RPC infrastructure), Phase 2 (orderbook data), Phase 3 (baseline execution manager)

**Requirements**: REQ-4.1, REQ-4.2, REQ-4.3, REQ-4.4, REQ-4.5

**Success Criteria** (what must be TRUE):
   1. Multi-leg orders are submitted concurrently using goroutines and errgroup, with cancellation of pending legs if any leg fails
   2. Fill detection extracts fill quantity and price from transaction receipt logs, triggering position reconciliation
   3. Hedge orders are executed for unhedged amounts on partial fills within 100ms, with same safety checks as original orders
   4. Position reconciliation adjusts per-market exposure, global exposure, and reserved positions based on actual fills
   5. Order cancellation requests wait for confirmation with 5-second timeout and retry logic

**Active Items from PROJECT.md**:
- Fill detection and position reconciliation

**Blockers**:
- Partial fill handling may need iteration during implementation

**Dependencies**:
- Internal: Phase 1 (RPC), Phase 2 (orderbook), Phase 3 (execution manager)
- External: golang.org/x/sync (errgroup for goroutine coordination)

**Plans**: TBD (to be determined during planning)

### Phase 5: Kalshi Integration (Optional)

**Goal**: System implements Kalshi REST and WebSocket clients for cross-venue arbitrage detection and execution

**Depends on**: Phase 2 (orderbook data pattern), Phase 3 (execution manager pattern)

**Requirements**: REQ-5.1, REQ-5.2, REQ-5.3

**Success Criteria** (what must be TRUE):
   1. Kalshi REST client submits orders, queries balances, and fetches market metadata with API key authentication and rate limiting
   2. Kalshi WebSocket client connects, authenticates, parses orderbook updates, and emits MarketTick events to tickChan
   3. Cross-Venue Spreader matches markets by underlying asset, detects inverted spreads between Polymarket and Kalshi, and emits opportunities if spread >3.5%

**Active Items from PROJECT.md**:
- None (marked as out of scope in PROJECT.md)

**Blockers**:
- Kalshi API documentation not researched (HIGH research flag - requires `/gsd:research-phase` before implementation)

**Dependencies**:
- Internal: Phase 2, Phase 3
- External: Kalshi REST API, Kalshi WebSocket API

**Plans**: TBD (to be determined during planning)

## Progress

| Phase | Plans Complete | Status |
|-------|----------------|--------|-----------|
| 1. Polygon RPC Foundation | TBD | Not started | - |
| 2. Real-Time Orderbook Integration | TBD | Not started | - |
| 3. Execution Manager | TBD | Not started | - |
| 4. Concurrent Execution & Fill Detection | TBD | Not started | - |
| 5. Kalshi Integration | TBD | Not started | - |

## Research Flags

**Phases likely needing deeper research during planning:**
- **Phase 2 (Orderbook):** Gamma API MessagePack protocol not verified; rate limits unknown; may need direct documentation review
- **Phase 5 (Kalshi):** API endpoints, authentication, rate limits, WebSocket protocol not researched; definitely needs `/gsd:research-phase`

**Phases with standard patterns (skip research-phase):**
- **Phase 1 (RPC):** Well-documented (go-ethereum, EIP-1559, Polygon RPC); production providers need pricing validation but patterns standard
- **Phase 3 (Execution):** Standard Go orchestration; Circuit Breaker and Position Tracker already implemented; interfaces clear
- **Phase 4 (Concurrent):** Standard Go concurrency (errgroup, goroutines); domain logic for fills needs iteration but not research phase
