# Roadmap: Poly-Bot High-Frequency Arbitrage Engine

## Overview

This roadmap transforms poly-bot from a codebase with foundational components into a production arbitrage engine capable of executing profitable trades within 100-300ms windows. The journey progresses through five phases: establishing Polygon RPC infrastructure for transaction management, integrating real-time Gamma WebSocket orderbook data, building execution manager with safety checks, adding concurrent execution refinements, and optionally integrating Kalshi for cross-venue arbitrage. Each phase delivers verifiable capabilities that build incrementally toward the goal of profitable, low-latency arbitrage on prediction markets.

## Phases

**Phase Numbering:**
- Integer phases (1, 2, 3, 4, 5): Planned milestone work
- Decimal phases (e.g., 2.1): Urgent insertions (marked with INSERTED)

---

## Phase 1: Polygon RPC Foundation

**Goal:** Establish reliable Polygon blockchain interaction for transaction management, balance queries, and receipt monitoring.

### Plans

**Plans:** 4 plans

- [ ] 01-01-PLAN.md — RPC Client Pool with health checks and error classification
- [ ] 01-02-PLAN.md — EIP-1559 Transaction Construction and USDC Balance Queries
- [ ] 01-03-PLAN.md — Transaction Broadcast with retry logic
- [ ] 01-04-PLAN.md — Transaction Receipt Monitoring with timeout handling

### Milestones

1. **RPC Client Pool** (REQ-1.1)
   - Implement pool of 3-5 RPC endpoints with round-robin rotation
   - Add health checks (30s interval) and automatic dead endpoint removal
   - Rate limit to 20 concurrent calls per endpoint

2. **EIP-1559 Transaction Construction** (REQ-1.2)
   - Build transactions with dynamic gas fees (maxFeePerGas, maxPriorityFeePerGas)
   - Query eth_feeHistory for base fee estimation
   - Implement nonce management with pending block parameter

3. **Transaction Broadcast** (REQ-1.3)
   - Broadcast via eth_sendRawTransaction with retry logic
   - Classify RPC errors (retryable vs non-retryable)
   - Return transaction hash for tracking

4. **USDC Balance Queries** (REQ-1.4)
   - Query ERC-20 USDC balance via eth_call
   - Implement 5-second cache with invalidation on new blocks
   - Validate balance before order placement

5. **Transaction Receipt Monitoring** (REQ-1.5)
   - Poll eth_getTransactionReceipt every 2 seconds
   - Handle 30-second confirmation timeout
   - Extract gas used and block number for latency measurement

6. **RPC Error Handling** (REQ-1.6)
   - Classify errors: network, timeout, rate limit, invalid nonce, insufficient funds
   - Implement exponential backoff for retryable errors
   - Track error rates for circuit breaker tripping

### Success Criteria

- [x] Transaction receipts monitored with 30-second timeout
- [x] RPC errors classified with retry logic
- [ ] RPC client pool with 3-5 endpoints operational
- [ ] RPC pool health check success rate >95% across all endpoints
- [ ] EIP-1559 transaction construction success rate >98%
- [ ] USDC balance queries accurate within 0.01 USDC (verified vs blockchain explorer)
- [ ] RPC call latency <100ms (p95) across all endpoints
- [ ] All unit tests pass (80%+ coverage)

### Blockers

**Production provider selection**: Polygon RPC provider (OnFinality vs Chainstack vs dRPC) needs pricing/latency validation before production deployment. Research during planning phase required.

---

## Phase 2: Real-Time Orderbook Integration

**Goal:** Parse Gamma WebSocket orderbook data in real-time and feed strategies with accurate price information.

### Plans

**Plans:** 4 plans

- [ ] 02-01-PLAN.md — Message parser and local orderbook state (dual-format parsing, thread-safe orderbook with RWMutex, sorted levels, depth limiting)
- [ ] 02-02-PLAN.md — Orderbook manager with snapshot support (sequence tracking, gap detection, rate limiting, gamma REST integration)
- [ ] 02-03-PLAN.md — MarketTick emission and WebSocket client updates (spread calculation, non-blocking writes, CLOB endpoint, reconnection)
- [ ] 02-04-PLAN.md — Dutch Book Scanner strategy (inverted spread detection, min spread filter, latency measurement, opportunity emission)

### Milestones

1. **Gamma WebSocket MessagePack Parsing** (REQ-2.1)
   - Connect to wss://gamma-api.polymarket.com
   - Decode MessagePack v5 binary messages
   - Identify message types: heartbeat, orderbook_update, snapshot, trade

2. **Local Orderbook State Management** (REQ-2.2)
   - Maintain per-market orderbook with sync.RWMutex
   - Handle snapshot messages (full replacement) and update messages (incremental)
   - Sort bids descending, asks ascending
   - Limit depth to top 20 levels per side

3. **Orderbook Snapshot and Gap Handling** (REQ-2.3)
   - Request snapshot on startup for subscribed markets
   - Track sequence numbers for gap detection
   - On gap: drop updates, request new snapshot, rate limit to 1 request/5s/market

4. **MarketTick Event Emission** (REQ-2.4)
   - Emit MarketTick on each orderbook_update or trade
   - Calculate spread percentage: ((ask - bid) / bid) * 100
   - Non-blocking writes to tickChan (buffer: 1000)
   - Track dropped tick count

5. **Dutch Book Strategy Integration** (REQ-2.5)
   - Detect inverted spreads (ask < bid) within same market
   - Filter by min spread (3.5%)
   - Emit opportunities to oppChan only if detection latency <50ms

6. **Cross-Venue Spreader Integration** (REQ-2.6)
   - Match markets by question text or underlying asset
   - Detect inverted spreads between Polymarket and Kalshi
   - Note: Kalshi integration deferred to Phase 5

### Success Criteria

- [x] Spread >3.5% detection from real orderbook data
- [ ] MessagePack parsing processing rate >1000 messages/second (p95)
- [ ] Orderbook state synchronization accuracy >99.9% (no gaps in sequence numbers)
- [ ] Snapshot recovery time <5 seconds from gap detection
- [ ] Dropped tick count <1% of total ticks under load
- [ ] WebSocket message processing <20ms per message (p95)
- [ ] Orderbook update latency <50ms (tick receipt → tickChan write)
- [ ] Dutch Book Scanner detects opportunities from real data
- [ ] All unit tests pass (80%+ coverage)

### Blockers

**Gamma API MessagePack protocol**: MessagePack binary protocol not confirmed by research. Gamma API rate limits unknown. Review official API documentation directly during planning.

---

## Phase 3: Execution Manager

**Goal:** Orchestrate order placement with pre-flight safety checks, position tracking, and latency monitoring.

### Milestones

1. **Pre-Flight Safety Checks** (REQ-3.1)
   - Circuit breaker health: latency <200ms, failures <3, drawdown <$500
   - Position limits: per-market <$1,000, global <$10,000
   - Balance check: available > order amount + $50 buffer
   - All checks <10ms latency, cached for 5 seconds

2. **Order Placement via Polymarket CLOB API** (REQ-3.2)
   - Submit limit orders to POST https://clob.polymarket.com/api/orders
   - Sign with private key for authentication
   - Generate UUID for client order ID
   - Submission latency <100ms

3. **Position Reservation and Reconciliation** (REQ-3.3)
   - Reserve positions before order placement
   - Two-phase commit: reserve pre-execution, reconcile post-execution
   - Reservation timeout: 60 seconds
   - Cleanup orphaned reservations every 10 minutes

4. **Latency and Failure Recording** (REQ-3.4)
   - Measure latency: opportunity → pre-flight → construction → API → fill
   - Aggregate p50/p95/p99 latencies (sliding 1-minute window)
   - Track failure counts per type for circuit breaker
   - Log metrics every 100 executions

5. **Circuit Breaker and Position Tracker Integration** (REQ-3.5)
   - Query Circuit Breaker status before each order
   - Query Position Tracker limits before each order
   - RPC/execution failures increment Circuit Breaker failure counter
   - Successful orders reserve positions

6. **Entry Point Integration** (REQ-3.6)
   - Wire all components in cmd/loki-arb/main.go
   - Initialize: RPC pool, exchange clients, strategies, execution manager, risk components, audit logger
   - Spawn goroutines for each component
   - Graceful shutdown on SIGINT/SIGTERM

### Success Criteria

- [x] Pre-flight checks with specific thresholds (<200ms, <3 failures, <$500)
- [x] Position reservation with 60-second timeout
- [x] Latency measurement with p50/p95/p99
- [ ] CLOB API order submission success rate >95%
- [ ] Component integration verified through integration tests
- [ ] End-to-end test: opportunity → order → audit log
- [ ] All integration tests pass

### Blockers

None (depends on Phase 1 and Phase 2 completion).

---

## Phase 4: Concurrent Execution & Fill Detection

**Goal:** Reduce exposure risk through parallel order placement and implement fill detection for hedge execution.

### Milestones

1. **Parallel Order Submission** (REQ-4.1)
   - Submit multi-leg orders concurrently using goroutines
   - Use golang.org/x/sync/errgroup for error coordination
   - Cancel pending legs on any failure
   - Measure latency improvement vs sequential

2. **Fill Detection via Transaction Receipts** (REQ-4.2)
   - Query transaction receipt on order completion
   - Extract fill quantity and price from logs
   - Trigger position reconciliation on fill
   - Cancel order if no fill after 30 seconds

3. **Hedge Order Execution** (REQ-4.3)
   - Detect partial fills (fill quantity < order quantity)
   - Submit hedge order for unhedged amount
   - Execute within 100ms of fill detection
   - Use same safety checks as original order

4. **Position Reconciliation** (REQ-4.4)
   - Adjust per-market and global exposure on fill
   - Replace reserved quantity with actual fill quantity
   - Release unfilled portion on partial fills
   - Cleanup orphaned reservations

5. **Order Cancellation with Confirmation** (REQ-4.5)
   - Delete via CLOB API: DELETE https://clob.polymarket.com/api/orders/{order_id}
   - Wait for confirmation (max 5 seconds)
   - Retry with exponential backoff (1s, 2s, 4s)
   - Log cancellation details

### Success Criteria

- [x] Hedge orders executed within 100ms
- [x] Order cancellation with 5-second timeout
- [ ] Parallel order submission reduces latency by >50% vs sequential (measured and logged)
- [ ] Fill detection success rate >98% (fills detected within 30s)
- [ ] Position reconciliation accuracy >99.9% (exposure matches actual fills)
- [ ] Exposure risk reduced from >5% (sequential) to <1% (parallel)
- [ ] All performance benchmarks met

### Blockers

None (depends on Phase 1-3 completion).

---

## Phase 5: Kalshi Integration (Optional)

**Goal:** Integrate Kalshi exchange for cross-venue arbitrage between Polymarket and Kalshi.

### Milestones

1. **Kalshi REST Client** (REQ-5.1)
   - Implement REST client with API key/secret auth
   - Order placement, balance queries, market metadata endpoints
   - Rate limiting (limits TBD from API docs)
   - Request timeout: 10 seconds

2. **Kalshi WebSocket Client** (REQ-5.2)
   - Connect to Kalshi WebSocket endpoint (URL TBD)
   - Authenticate with API key/signature
   - Parse orderbook updates and emit MarketTick
   - Reconnection with exponential backoff

3. **Cross-Venue Spreader Integration** (REQ-5.3)
   - Consume MarketTick from both Polymarket and Kalshi
   - Match markets by underlying asset (configurable logic)
   - Detect inverted spreads between venues
   - Emit cross-venue opportunities to oppChan

### Success Criteria

- [x] REST client with rate limiting
- [x] Spread >3.5% detection across venues
- [ ] WebSocket connection uptime >99%
- [ ] Cross-venue arbitrage profitable in backtesting
- [ ] Kalshi market orderbook accuracy >99%

### Blockers

**Kalshi API research**: Kalshi API documentation not researched. Execute `/gsd:research-phase` before implementation planning to verify endpoints, authentication, and rate limits.

---

## Non-Functional Requirements Progress

### NFR-1: Performance

| Metric | Target | Phase |
|--------|--------|-------|
| Orderbook update latency | <50ms | Phase 2 ✓ |
| Opportunity detection latency | <50ms | Phase 2 ✓ |
| Pre-flight check latency | <10ms | Phase 3 ✓ |
| Order submission latency | <100ms | Phase 3 ✓ |
| End-to-end execution latency | <300ms | Phase 3 ✓ |
| Parallel submission improvement | >50% | Phase 4 ✓ |
| RPC call latency | <100ms p95 | Phase 1 ✓ |
| WebSocket message processing | <20ms p95 | Phase 2 ✓ |

### NFR-2: Reliability

| Requirement | Target | Phase |
|-------------|--------|-------|
| Circuit breaker trip latency | <200ms | Phase 3 |
| Automatic reconnection | 5 attempts | Phase 2 |
| Audit log durability | fsync 100 rec/100ms | Existing |
| Configuration reload | Graceful restart | Phase 3 |
| Error logging | All errors | Phase 1 |

### NFR-3: Scalability

| Requirement | Target | Phase |
|-------------|--------|-------|
| Concurrent markets | 50+ | Configurable |
| Orders per second | 10+ | Configurable |
| Ticks per second | 1000+ | tickChan buffer |
| Opportunities per second | 100+ | oppChan buffer |
| Audit records per second | 10000+ | auditChan buffer |

---

## Backtesting Requirements (Pre-Existing)

**Note:** Backtesting requirements (BREQ-1, BREQ-2, BREQ-3) are **pre-existing functionality** and not part of roadmap phases. They represent features already implemented in the codebase:

- **BREQ-1: Historical Data Collection** - Gamma API client implemented in `internal/exchange/polymarket/gamma/client.go`
- **BREQ-2: Tick Data Replay** - Backtest runner implemented in `internal/backtest/runner.go`
- **BREQ-3: Backtest Metrics** - Metrics calculation implemented in `internal/backtest/runner.go`

---

## Phase Dependencies

```
Phase 1 (Polygon RPC Foundation)
    ↓
    ├──→ Phase 2 (Real-Time Orderbook)
    │       ↓
    │       └──→ Phase 3 (Execution Manager)
    │               ↓
    │               └──→ Phase 4 (Concurrent Execution)
    │
    └──→ Phase 5 (Kalshi Integration - Optional)
            (depends on Phase 2 patterns)
```

**Dependencies:**
- Phase 2: Depends on Phase 1 (RPC infrastructure not directly required but needed for later phases)
- Phase 3: Depends on Phase 1 (RPC infrastructure) and Phase 2 (orderbook data)
- Phase 4: Depends on Phase 1, 2, 3 (baseline execution)
- Phase 5: Depends on Phase 2 (orderbook patterns) and Phase 3 (execution patterns)

---

## Research Phase Triggers

Execute `/gsd:research-phase` before planning these phases:

- **Phase 2**: Gamma API MessagePack protocol, rate limits, WebSocket authentication
- **Phase 5**: Kalshi API endpoints, REST + WebSocket authentication, market matching logic

---

## Overall MVP Success

- [ ] Dutch Book arbitrage operational on Polymarket
- [ ] End-to-end latency <300ms (opportunity receipt → fill confirmation)
- [ ] P&L positive over 30-day backtesting period
- [ ] Circuit breaker prevents catastrophic losses
- [ ] Audit logs provide complete execution history
- [ ] System runs headlessly for 7+ days without manual intervention

---

**Document Version:** 1.2
**Status:** Roadmap Created (with verification improvements applied)
**Last Updated:** 2026-03-03
