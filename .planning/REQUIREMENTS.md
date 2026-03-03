# Poly-Bot Requirements

**Project:** High-Frequency Arbitrage Engine for Prediction Markets
**Version:** 1.0
**Last Updated:** 2026-03-03
**Based On:** Research SUMMARY.md and PROJECT.md

## Overview

This document defines requirements for the poly-bot arbitrage engine, organized by implementation phase. Requirements are derived from MVP features identified in research (table stakes that must exist for a functional product) and mapped to project architecture with acceptance criteria and existing codebase status.

**MVP Scope:** Single-venue Polymarket arbitrage with Dutch Book detection. Cross-venue Kalshi integration deferred to Phase 5.

## Requirement Classification

| Priority | Definition | Example |
|----------|------------|---------|
| **P1 (Must Have)** | Table stakes - missing features make product feel incomplete | Real-time orderbook, RPC transaction submission |
| **P2 (Should Have)** | Competitive advantages - refinements after baseline works | Concurrent order placement, sub-100ms latency |
| **P3 (Nice to Have)** | Defer to v2+ | MEV protection, multi-region deployment |

## Phase 1: Polygon RPC Foundation

**Rationale:** Direct Polygon RPC is foundational for all blockchain interactions (transaction broadcast, receipt monitoring, gas estimation). Research shows bypassing CLOB API middleware reduces latency 10x (500ms → 50ms), making this highest priority.

### REQ-1.1: Polygon RPC Client Pool

**Priority:** P1 (Must Have)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Polygon RPC Transaction Submission

**Requirement:**
System must provide a pool of Polygon RPC client instances with automatic endpoint rotation for load balancing and failover.

**Acceptance Criteria:**
- [ ] Pool contains 3-5 RPC endpoint instances (configurable via `config.yaml`)
- [ ] Client instances are rotated using round-robin selection algorithm
- [ ] Failed RPC calls trigger automatic endpoint rotation (max 3 rotations per call)
- [ ] All RPC calls use context with 10-second timeout
- [ ] Pool supports health checks with 30-second interval
- [ ] Dead endpoints are automatically removed from rotation after 3 consecutive failures
- [ ] Pool integrates with existing `POLY_RPC_URL` environment variable configuration
- [ ] Connection pooling limits concurrent RPC calls to 20 per endpoint (configurable)

**Verification:**
```bash
# Test RPC pool load balancing
go test ./internal/execution -v -run TestRPCClientPool

# Verify endpoint rotation under failure
go test ./internal/execution -v -run TestRPCClientPoolFailover
```

**Existing Codebase Status:**
- `internal/execution/signer.go` exists but no RPC client pool
- No existing Polygon RPC integration
- Environment variable `POLY_RPC_URL` defined but unused

---

### REQ-1.2: EIP-1559 Transaction Construction

**Priority:** P1 (Must Have)
**Status:** Partial (signer exists, no construction logic)
**Feature Source:** SUMMARY.md - Polygon RPC Transaction Submission

**Requirement:**
System must construct EIP-1559 compliant Polygon transactions with dynamic fee calculation and proper nonce management.

**Acceptance Criteria:**
- [ ] Transaction builder supports `maxFeePerGas` and `maxPriorityFeePerGas` fields
- [ ] Gas price calculation uses `eth_feeHistory` to query recent block trends (last 10 blocks)
- [ ] `maxFeePerGas` = `baseFee` + `maxPriorityFeePerGas` (with 20% buffer for volatility)
- [ ] `maxPriorityFeePerGas` defaults to 2 Gwei (configurable via `config.yaml`)
- [ ] Nonce is fetched via `eth_getTransactionCount` before each transaction
- [ ] Nonce includes `pending` block parameter to account for in-flight transactions
- [ ] Transaction includes EIP-155 replay protection (chain ID 137 for Polygon)
- [ ] Gas limit is estimated via `eth_estimateGas` with 10% buffer
- [ ] Transaction builder supports Polymarket USDC token (0x3c499c542cef5e38bb1c17c33c6...)

**Verification:**
```bash
# Test EIP-1559 construction
go test ./internal/execution -v -run TestEIP1559Transaction

# Verify gas estimation accuracy
go test ./internal/execution -v -run TestGasEstimation
```

**Existing Codebase Status:**
- `internal/execution/signer.go` has EIP-155 signing logic
- No transaction construction logic (order_builder.go not implemented)
- EIP-1559 fields (`maxFeePerGas`, `maxPriorityFeePerGas`) not used

---

### REQ-1.3: Transaction Broadcast via RPC

**Priority:** P1 (Must Have)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Polygon RPC Transaction Submission

**Requirement:**
System must broadcast signed transactions to Polygon blockchain via `eth_sendRawTransaction` RPC method with retry logic.

**Acceptance Criteria:**
- [ ] Broadcast uses `eth_sendRawTransaction` RPC method with signed transaction hex
- [ ] Failed broadcasts are retried with exponential backoff (1s, 2s, 4s, 8s max)
- [ ] RPC errors are classified: retryable (network, timeout) vs non-retryable (insufficient funds, invalid nonce)
- [ ] Non-retryable errors are logged to audit channel with full error details
- [ ] Successful broadcast returns transaction hash
- [ ] Transaction hash is immediately emitted to audit channel for tracking
- [ ] Broadcast timeout is 10 seconds (configurable via `config.yaml`)
- [ ] Concurrent broadcasts use separate RPC pool instances to avoid rate limiting

**Verification:**
```bash
# Test transaction broadcast
go test ./internal/execution -v -run TestTransactionBroadcast

# Verify retry logic under RPC errors
go test ./internal/execution -v -run TestBroadcastRetryLogic
```

**Existing Codebase Status:**
- No RPC broadcast implementation
- `PlaceOrder` method uses CLOB API placeholder
- No retry logic for transaction failures

---

### REQ-1.4: USDC Balance Queries

**Priority:** P1 (Must Have)
**Status:** Not Started (mock data only)
**Feature Source:** SUMMARY.md - Balance Queries
**Addresses PROJECT.md Active Item:** USDC balance query via Polygon RPC

**Requirement:**
System must query ERC-20 USDC token balance from Polygon blockchain to prevent insufficient balance errors.

**Acceptance Criteria:**
- [ ] Balance query uses `eth_call` with USDC contract `balanceOf(address)` method ID (0x70a08231)
- [ ] USDC contract address is configurable (default: 0x3c499c542cef5e38bb1c17c33c6...)
- [ ] Query returns balance in smallest unit (wei), converted to USDC decimals (6)
- [ ] Balance is cached for 5 seconds to avoid redundant RPC calls
- [ ] Cache invalidates on new block events (via `eth_subscribe` to newHeads)
- [ ] Query timeout is 5 seconds (configurable via `config.yaml`)
- [ ] Failed queries emit error to audit channel
- [ ] Balance is logged at startup for verification

**Verification:**
```bash
# Test USDC balance query
go test ./internal/execution -v -run TestUSDCBalanceQuery

# Verify balance caching
go test ./internal/execution -v -run TestBalanceCache
```

**Existing Codebase Status:**
- `GetBalance()` returns mock data in `internal/exchange/polymarket/client.go`
- No USDC contract integration
- No balance caching

---

### REQ-1.5: Transaction Receipt Monitoring

**Priority:** P1 (Must Have)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Transaction Confirmation Monitoring

**Requirement:**
System must monitor transaction receipts to confirm order execution with configurable timeout handling.

**Acceptance Criteria:**
- [ ] Receipt polling uses `eth_getTransactionReceipt` RPC method with transaction hash
- [ ] Polling interval is 2 seconds (configurable via `config.yaml`)
- [ ] Confirmation timeout is 30 seconds (matches Polymarket confirm timeout from config)
- [ ] Receipt indicates success when `status` field is `0x1`
- [ ] Failed transactions (status `0x0`) emit error to audit channel with revert reason if available
- [ ] Pending transactions (no receipt) trigger timeout error after 30s
- [ ] Gas used is recorded in audit log for cost analysis
- [ ] Block number is recorded for latency measurement
- [ ] Receipt monitoring is non-blocking (spawned as goroutine)

**Verification:**
```bash
# Test receipt monitoring
go test ./internal/execution -v -run TestReceiptMonitoring

# Verify timeout handling
go test ./internal/execution -v -run TestReceiptTimeout
```

**Existing Codebase Status:**
- No receipt monitoring implementation
- No timeout handling
- No gas usage tracking

---

### REQ-1.6: RPC Error Handling

**Priority:** P1 (Must Have)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Basic Error Handling

**Requirement:**
System must handle RPC errors gracefully with classification, retry logic, and audit logging.

**Acceptance Criteria:**
- [ ] RPC errors are classified into categories: network, timeout, rate limit, invalid nonce, insufficient funds
- [ ] Retryable errors (network, timeout) trigger exponential backoff (1s, 2s, 4s, 8s max)
- [ ] Non-retryable errors (invalid nonce, insufficient funds) fail immediately with detailed error message
- [ ] All errors are emitted to audit channel with: timestamp, error type, transaction hash (if applicable), error message
- [ ] Error rate is tracked per RPC endpoint for health monitoring
- [ ] Circuit breaker trips if error rate exceeds 10% in 1-minute window
- [ ] Error messages never log sensitive data (private keys, full transaction hex)

**Verification:**
```bash
# Test RPC error classification
go test ./internal/execution -v -run TestRPCErrorClassification

# Verify retry logic
go test ./internal/execution -v -run TestRPCErrorRetry
```

**Existing Codebase Status:**
- No RPC error handling
- No error classification
- Audit logging exists but not integrated with RPC errors

---

## Phase 2: Real-Time Orderbook Integration

**Rationale:** Orderbook reconstruction is prerequisite for opportunity detection. Strategies need accurate bid/ask prices. Gamma WebSocket uses MessagePack binary protocol (3x smaller than JSON), and research shows existing client only handles heartbeats.

### REQ-2.1: Gamma WebSocket MessagePack Parsing

**Priority:** P1 (Must Have)
**Status:** Partial (WebSocket exists, no orderbook parsing)
**Feature Source:** SUMMARY.md - Real-time WebSocket Orderbook
**Addresses PROJECT.md Active Item:** Real-time orderbook parsing from Gamma WebSocket

**Requirement:**
System must parse Gamma WebSocket messages using MessagePack binary protocol to extract orderbook updates.

**Acceptance Criteria:**
- [ ] WebSocket connection established to `wss://gamma-api.polymarket.com`
- [ ] Incoming messages are decoded using MessagePack v5 binary format
- [ ] Message types are identified: `heartbeat`, `orderbook_update`, `snapshot`, `trade`
- [ ] `orderbook_update` messages contain: market ID, timestamp, bid prices, ask prices, bid quantities, ask quantities
- [ ] `trade` messages contain: market ID, price, quantity, side (buy/sell), timestamp
- [ ] Message timestamps are validated (reject messages >5 seconds in future)
- [ ] Malformed messages are logged but don't crash connection
- [ ] WebSocket reconnection attempts with exponential backoff (1s, 2s, 4s, 8s, 16s max)

**Verification:**
```bash
# Test MessagePack parsing
go test ./internal/exchange/polymarket -v -run TestMessagePackParsing

# Verify message type handling
go test ./internal/exchange/polymarket -v -run TestMessageTypes
```

**Existing Codebase Status:**
- `internal/exchange/polymarket/client.go` has WebSocket connection
- `handleMessage` only handles "heartbeat" type
- MessagePack v5.4.1 in use but not parsing orderbook data

---

### REQ-2.2: Local Orderbook State Management

**Priority:** P1 (Must Have)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Orderbook Reconstruction

**Requirement:**
System must maintain local orderbook state with incremental updates from WebSocket deltas.

**Acceptance Criteria:**
- [ ] Orderbook state is stored per market ID in thread-safe data structure (`sync.RWMutex`)
- [ ] `snapshot` messages replace entire orderbook state
- [ ] `orderbook_update` messages apply incremental changes (insert/update/remove price levels)
- [ ] Bid side is sorted descending (highest price first)
- [ ] Ask side is sorted ascending (lowest price first)
- [ ] Price levels with quantity 0 are removed from orderbook
- [ ] Orderbook depth is limited to top 20 levels per side (configurable)
- [ ] Gap detection: if sequence numbers jump, request new snapshot from API
- [ ] Orderbook state is exported for debugging on request (JSON format)

**Verification:**
```bash
# Test orderbook state management
go test ./internal/exchange/polymarket -v -run TestOrderbookState

# Verify incremental updates
go test ./internal/exchange/polymarket -v -run TestIncrementalUpdates

# Verify gap detection
go test ./internal/exchange/polymarket -v -run TestGapDetection
```

**Existing Codebase Status:**
- No orderbook state management
- No incremental update logic
- No gap detection

---

### REQ-2.3: Orderbook Snapshot and Gap Handling

**Priority:** P1 (Must Have)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Orderbook Reconstruction

**Requirement:**
System must handle orderbook snapshots and gap recovery to ensure state consistency.

**Acceptance Criteria:**
- [ ] Snapshot API endpoint is queried on connection startup for subscribed markets
- [ ] Snapshot response contains: market ID, full bid/ask levels, sequence number
- [ ] Sequence numbers are tracked per market for gap detection
- [ ] Gap detected when incoming sequence number != expected + 1
- [ ] On gap detection: drop all updates, request new snapshot from API
- [ ] Snapshot requests are rate-limited to 1 request per market per 5 seconds
- [ ] If 3 consecutive snapshot requests fail, mark market as unhealthy
- [ ] Unhealthy markets stop emitting `MarketTick` events

**Verification:**
```bash
# Test snapshot handling
go test ./internal/exchange/polymarket -v -run TestSnapshotHandling

# Verify gap recovery
go test ./internal/exchange/polymarket -v -run TestGapRecovery
```

**Existing Codebase Status:**
- No snapshot handling
- No sequence number tracking
- No gap recovery logic

---

### REQ-2.4: MarketTick Event Emission

**Priority:** P1 (Must Have)
**Status:** Partial (stub exists, no real data)
**Feature Source:** SUMMARY.md - Real-time WebSocket Orderbook

**Requirement:**
System must emit `MarketTick` events to `tickChan` (buffer: 1000) with orderbook data for strategy consumption.

**Acceptance Criteria:**
- [ ] `MarketTick` emitted on each `orderbook_update` or `trade` message
- [ ] `MarketTick` contains: market ID, timestamp, best bid price, best bid quantity, best ask price, best ask quantity, spread percentage
- [ ] Spread percentage is calculated: `((ask - bid) / bid) * 100`
- [ ] Events are written to `tickChan` using non-blocking `select default:` to avoid backpressure
- [ ] If `tickChan` is full, event is dropped and counted as dropped tick metric
- [ ] Dropped tick count is logged to audit channel every 100 ticks
- [ ] Ticks from different markets are emitted concurrently (no serialization)

**Verification:**
```bash
# Test MarketTick emission
go test ./internal/exchange/polymarket -v -run TestMarketTickEmission

# Verify non-blocking writes
go test ./internal/exchange/polymarket -v -run TestNonBlockingTickWrites
```

**Existing Codebase Status:**
- `MarketTick` type defined in `internal/domain/types.go`
- `tickChan` exists in data flow architecture
- No real orderbook data emission (only stub data)

---

### REQ-2.5: Integration with Dutch Book Strategy

**Priority:** P1 (Must Have)
**Status:** Existing (strategy implemented, needs real data)
**Feature Source:** SUMMARY.md - Opportunity Detection

**Requirement:**
System must integrate real-time orderbook data with existing Dutch Book Scanner strategy for arbitrage detection.

**Acceptance Criteria:**
- [ ] Dutch Book Scanner consumes `MarketTick` events from `tickChan`
- [ ] Scanner detects inverted spreads (ask < bid) within same market
- [ ] Scanner calculates expected profit: `abs(bid - ask) * min_quantity`
- [ ] Opportunities are emitted to `oppChan` (buffer: 100) only if spread > min spread (3.5% from config)
- [ ] Opportunity includes: market ID, bid price/quantity, ask price/quantity, expected profit, timestamp
- [ ] Scanner filters out stale data (reject ticks >1 second old)
- [ ] Detection latency <50ms from tick receipt to opportunity emission

**Verification:**
```bash
# Test Dutch Book detection
go test ./internal/strategy -v -run TestDutchBookScanner

# Verify integration with real orderbook data
go test ./internal/strategy -v -run TestDutchBookWithOrderbook
```

**Existing Codebase Status:**
- `internal/strategy/dutch_book_scanner.go` exists and implements detection logic
- Strategy interface defined
- Consumes `tickChan`, emits to `oppChan`
- Working but needs real orderbook data (currently uses stub data)

---

### REQ-2.6: Integration with Cross-Venue Spreader Strategy

**Priority:** P1 (Must Have)
**Status:** Existing (strategy implemented, needs real data)
**Feature Source:** SUMMARY.md - Opportunity Detection

**Requirement:**
System must integrate real-time orderbook data with existing Cross-Venue Spreader strategy for cross-exchange arbitrage detection.

**Acceptance Criteria:**
- [ ] Cross-Venue Spreader consumes `MarketTick` events from `tickChan`
- [ ] Scanner detects inverted spreads between Polymarket and Kalshi markets
- [ ] Scanner matches markets by question text or underlying asset (configurable matching logic)
- [ ] Opportunities are emitted to `oppChan` only if spread > min spread (3.5% from config)
- [ ] Opportunity includes: venue A market ID, venue A bid/ask, venue B market ID, venue B bid/ask, expected profit, timestamp
- [ ] Scanner handles venue-specific orderbook differences (price decimals, quantity units)
- [ ] Note: Kalshi integration not yet implemented (deferred to Phase 5), so strategy will only detect opportunities when both markets have data

**Verification:**
```bash
# Test Cross-Venue Spreader
go test ./internal/strategy -v -run TestCrossVenueSpreader

# Verify market matching logic
go test ./internal/strategy -v -run TestMarketMatching
```

**Existing Codebase Status:**
- `internal/strategy/cross_venue_spreader.go` exists and implements detection logic
- Strategy interface defined
- Consumes `tickChan`, emits to `oppChan`
- Working but needs real orderbook data and Kalshi exchange client

---

## Phase 3: Execution Manager

**Rationale:** Orchestrates order placement with safety checks. Research emphasizes guard pattern with pre-flight validation (circuit breaker, position limits, balance) to fail fast before expensive operations.

### REQ-3.1: Pre-Flight Safety Checks

**Priority:** P1 (Must Have)
**Status:** Not Started (manager stub exists)
**Feature Source:** SUMMARY.md - Order Placement
**Addresses PROJECT.md Active Item:** Execution manager for order lifecycle management

**Requirement:**
System must validate conditions before order placement using guard pattern with circuit breaker, position limits, and balance checks.

**Acceptance Criteria:**
- [ ] Circuit breaker health check: verify latency <200ms (from config), consecutive failures <3 (from config), drawdown <$500 (from config)
- [ ] Position limit check: verify per-market exposure <$1,000 (from config), global exposure <$10,000 (from config)
- [ ] Balance check: verify available USDC balance > required order amount + buffer ($50 from config)
- [ ] All checks must pass before order construction (fail-fast pattern)
- [ ] Failed checks emit error to audit channel with: check type, failure reason, opportunity ID
- [ ] Failed checks do not trigger circuit breaker (only RPC/execution failures do)
- [ ] Pre-flight latency <10ms (measured from opportunity receipt to check completion)
- [ ] Check results are cached for 5 seconds to avoid redundant queries

**Verification:**
```bash
# Test pre-flight checks
go test ./internal/execution -v -run TestPreflightChecks

# Verify fail-fast behavior
go test ./internal/execution -v -run TestFailFast
```

**Existing Codebase Status:**
- `internal/execution/manager.go` exists but is stub
- Circuit breaker exists in `internal/risk/circuit_breaker.go`
- Position tracker exists in `internal/risk/position_tracker.go`
- No integration of checks with execution manager

---

### REQ-3.2: Order Placement via Polymarket CLOB API

**Priority:** P1 (Must Have)
**Status:** Not Started (CLOB API placeholder only)
**Feature Source:** SUMMARY.md - Order Placement

**Requirement:**
System must submit limit orders to Polymarket CLOB API for off-chain orderbook matching.

**Acceptance Criteria:**
- [ ] Order submission uses CLOB API: `POST https://clob.polymarket.com/api/orders`
- [ ] Order payload includes: token ID, side (buy/sell), price, size (in USDC), order type (limit), client order ID
- [ ] Client order ID is generated as UUID for order tracking
- [ ] Order is signed with private key for authentication
- [ ] API response includes: order ID, status, timestamp
- [ ] Failed submissions are retried with exponential backoff (1s, 2s, 4s max)
- [ ] Order timeout is 5 seconds (configurable via `config.yaml`)
- [ ] Order submission latency <100ms (measured from opportunity to API call)
- [ ] Note: CLOB API places limit orders off-chain, Polygon RPC (from Phase 1) handles on-chain settlement

**Verification:**
```bash
# Test CLOB API order placement
go test ./internal/exchange/polymarket -v -run TestCLOBOrderPlacement

# Verify order signing
go test ./internal/exchange/polymarket -v -run TestOrderSigning
```

**Existing Codebase Status:**
- `PlaceOrder` method in `internal/exchange/polymarket/client.go` uses CLOB API placeholder
- No actual CLOB API integration
- No order signing for CLOB API

---

### REQ-3.3: Position Reservation and Reconciliation

**Priority:** P1 (Must Have)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Fill Detection

**Requirement:**
System must reserve positions before order placement and reconcile after fill detection to prevent overestimation.

**Acceptance Criteria:**
- [ ] Position reservation occurs before order placement (reserve per-market amount, global exposure)
- [ ] Reservation is recorded in Position Tracker with: market ID, reserved amount, timestamp, opportunity ID
- [ ] Two-phase commit: reserve pre-execution, reconcile post-execution (from fill detection)
- [ ] Reserved positions timeout after 60 seconds (configurable via `config.yaml`)
- [ ] Timeout triggers reservation release and error to audit channel
- [ ] Reconciliation adjusts reserved amount based on actual fill quantity
- [ ] Partial fills release only unfilled portion of reservation
- [ ] Orphaned reservations (no fill detected) are cleaned up every 10 minutes
- [ ] Reservation status is emitted to audit channel for manual recovery

**Verification:**
```bash
# Test position reservation
go test ./internal/risk -v -run TestPositionReservation

# Verify reconciliation logic
go test ./internal/risk -v -run TestPositionReconciliation

# Verify timeout handling
go test ./internal/risk -v -run TestReservationTimeout
```

**Existing Codebase Status:**
- Position tracker exists in `internal/risk/position_tracker.go`
- No reservation/reconciliation logic implemented

---

### REQ-3.4: Latency and Failure Recording

**Priority:** P1 (Must Have)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Order Placement
**Addresses PROJECT.md Active Item:** Latency metrics and monitoring

**Requirement:**
System must record execution latency and failures for performance monitoring and debugging.

**Acceptance Criteria:**
- [ ] Latency measured at each stage: opportunity receipt → pre-flight checks → order construction → API submission → fill detection
- [ ] End-to-end latency recorded (opportunity receipt to fill confirmation)
- [ ] Stage latencies are aggregated: p50, p95, p99 (sliding 1-minute window)
- [ ] Failures are classified: pre-flight failure, API error, timeout, fill failure
- [ ] Failure count is tracked per type for circuit breaker
- [ ] Latency metrics are emitted to audit channel every 100 executions
- [ ] Latency >200ms triggers warning to audit channel
- [ ] Latency >500ms triggers circuit breaker trip

**Verification:**
```bash
# Test latency recording
go test ./internal/execution -v -run TestLatencyRecording

# Verify failure classification
go test ./internal/execution -v -run TestFailureClassification
```

**Existing Codebase Status:**
- No latency measurement
- No failure recording
- Audit logging exists but not integrated with execution metrics

---

### REQ-3.5: Integration with Circuit Breaker and Position Tracker

**Priority:** P1 (Must Have)
**Status:** Not Started (manager stub, components exist)
**Feature Source:** SUMMARY.md - Order Placement

**Requirement:**
System must integrate execution manager with existing Circuit Breaker and Position Tracker for safety enforcement.

**Acceptance Criteria:**
- [ ] Execution manager queries Circuit Breaker status before order placement
- [ ] Execution manager queries Position Tracker limits before order placement
- [ ] RPC/execution failures increment Circuit Breaker failure counter
- [ ] Successful orders reserve positions in Position Tracker
- [ ] Circuit Breaker trip stops all new orders (pre-flight checks fail)
- [ ] Position limit exceeded stops orders for specific market
- [ ] Global exposure exceeded stops all orders
- [ ] Integration is testable via mocks (no real RPC/API calls needed)

**Verification:**
```bash
# Test Circuit Breaker integration
go test ./internal/execution -v -run TestCircuitBreakerIntegration

# Test Position Tracker integration
go test ./internal/execution -v -run TestPositionTrackerIntegration

# Test end-to-end safety enforcement
go test ./internal/execution -v -run TestSafetyEnforcement
```

**Existing Codebase Status:**
- Circuit breaker exists in `internal/risk/circuit_breaker.go`
- Position tracker exists in `internal/risk/position_tracker.go`
- No integration with execution manager

---

### REQ-3.6: Entry Point Integration

**Priority:** P1 (Must Have)
**Status:** Not Started (main.go stub exists)
**Feature Source:** SUMMARY.md - Entry Point
**Addresses PROJECT.md Active Item:** Entry point (cmd/loki-arb/main.go) integration

**Requirement:**
System must wire all components (exchange, strategies, execution, risk, audit) in `cmd/loki-arb/main.go`.

**Acceptance Criteria:**
- [ ] Load configuration from `config/config.yaml` + environment variables
- [ ] Initialize RPC client pool (from Phase 1)
- [ ] Initialize exchange clients (Polymarket WebSocket)
- [ ] Initialize strategies (Dutch Book Scanner, Cross-Venue Spreader)
- [ ] Initialize execution manager (from Phase 3)
- [ ] Initialize risk components (Circuit Breaker, Position Tracker)
- [ ] Initialize audit logger (async JSONL with daily rotation)
- [ ] Spawn goroutines for: exchange subscription (one per exchange), strategy execution (one per strategy), execution manager, audit logger
- [ ] Graceful shutdown on SIGINT/SIGTERM: cancel contexts, drain channels, flush audit logs
- [ ] Startup logs component initialization status
- [ ] Error on startup causes non-zero exit code

**Verification:**
```bash
# Test main.go startup/shutdown
go test ./cmd/loki-arb -v -run TestMainStartup

# Verify component wiring
go test ./cmd/loki-arb -v -run TestComponentWiring

# Verify graceful shutdown
go test ./cmd/loki-arb -v -run TestGracefulShutdown
```

**Existing Codebase Status:**
- `cmd/loki-arb/main.go` exists but is stub (no component wiring)
- Configuration loading exists in `internal/config/`
- No orchestration of components

---

## Phase 4: Concurrent Execution & Fill Detection

**Rationale:** Research shows concurrent order placement reduces exposure risk from >5% (sequential) to <1% (parallel). Fill detection enables hedge order execution to prevent unhedged positions. These are P2 features.

### REQ-4.1: Parallel Order Submission

**Priority:** P2 (Should Have)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Concurrent Order Placement

**Requirement:**
System must submit orders concurrently using goroutines to reduce exposure risk.

**Acceptance Criteria:**
- [ ] Multi-leg orders (e.g., buy YES + sell NO) submitted in parallel goroutines
- [ ] Parallel submission uses `golang.org/x/sync/errgroup` for error coordination
- [ ] Timeout for parallel submission is 10 seconds (configurable)
- [ ] If any leg fails, all pending legs are cancelled
- [ ] Order cancellation waits for confirmation (max 5 seconds)
- [ ] Parallel submission reduces end-to-end latency vs sequential (measured and logged)
- [ ] Concurrency limit is 5 simultaneous order submissions (configurable)
- [ ] Thread-safe order ID tracking for parallel submissions

**Verification:**
```bash
# Test parallel order submission
go test ./internal/execution -v -run TestParallelOrderSubmission

# Verify failure cancellation
go test ./internal/execution -v -run TestParallelFailureCancellation

# Benchmark: sequential vs parallel
go test ./internal/execution -bench=TestSequentialVsParallel
```

**Existing Codebase Status:**
- No concurrent order submission
- Order submission is sequential in existing stub

---

### REQ-4.2: Fill Detection via Transaction Receipts

**Priority:** P2 (Should Have)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Fill Detection
**Addresses PROJECT.md Active Item:** Fill detection and position reconciliation

**Requirement:**
System must detect order fills via transaction receipt analysis to trigger position reconciliation.

**Acceptance Criteria:**
- [ ] Transaction receipt is queried on order completion (from Phase 1.5)
- [ ] Receipt includes: transaction hash, status, gas used, logs
- [ ] Order fill is detected from receipt logs (order filled event)
- [ ] Fill quantity is extracted from log data (USDC amount filled)
- [ ] Fill price is extracted from log data (price per token)
- [ ] Fill detection triggers position reconciliation (adjust reserved amount)
- [ ] Partial fills release unfilled portion of reservation
- [ ] No fill detected after 30 seconds triggers order cancellation
- [ ] Fill details are emitted to audit channel

**Verification:**
```bash
# Test fill detection
go test ./internal/execution -v -run TestFillDetection

# Verify partial fill handling
go test ./internal/execution -v -run TestPartialFill

# Verify position reconciliation
go test ./internal/execution -v -run TestPositionReconciliationOnFill
```

**Existing Codebase Status:**
- No fill detection
- No transaction receipt analysis for fills
- Receipt monitoring exists (REQ-1.5) but not used for fill detection

---

### REQ-4.3: Hedge Order Execution

**Priority:** P2 (Should Have)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Fill Detection & Hedge Execution

**Requirement:**
System must execute hedge orders on partial fills to prevent unhedged exposure.

**Acceptance Criteria:**
- [ ] Partial fill detected (fill quantity < order quantity)
- [ ] Unhedged amount calculated: order quantity - fill quantity
- [ ] Hedge order submitted for unhedged amount on same market (opposite side)
- [ ] Hedge order execution latency <100ms (measured from fill detection)
- [ ] Hedge order uses same safety checks as original order
- [ ] Hedge order failure triggers circuit breaker (high risk)
- [ ] Hedge order details logged to audit channel
- [ ] Hedge order is tracked separately (not part of original opportunity)

**Verification:**
```bash
# Test hedge order execution
go test ./internal/execution -v -run TestHedgeOrderExecution

# Verify hedge order failure handling
go test ./internal/execution -v -run TestHedgeOrderFailure
```

**Existing Codebase Status:**
- No hedge order logic
- No partial fill handling

---

### REQ-4.4: Position Reconciliation

**Priority:** P2 (Should Have)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Fill Detection

**Requirement:**
System must reconcile positions based on actual fills to maintain accurate exposure tracking.

**Acceptance Criteria:**
- [ ] Position reconciliation occurs after fill detection
- [ ] Reconciliation adjusts: per-market exposure, global exposure, reserved positions
- [ ] Actual fill quantity replaces reserved quantity in Position Tracker
- [ ] Partial fill reduces reserved amount by unfilled quantity
- [ ] Reconciliation emits event to audit channel with: market ID, old exposure, new exposure, fill quantity
- [ ] Reconciliation errors trigger circuit breaker (data inconsistency)
- [ ] Reconciliation is idempotent (safe to retry)
- [ ] Orphaned reservations (no fill after 60s) are automatically released

**Verification:**
```bash
# Test position reconciliation
go test ./internal/execution -v -run TestPositionReconciliation

# Verify orphaned reservation cleanup
go test ./internal/execution -v -run TestOrphanedReservationCleanup
```

**Existing Codebase Status:**
- No reconciliation logic
- Position tracker exists but no fill-based updates

---

### REQ-4.5: Order Cancellation with Confirmation

**Priority:** P2 (Should Have)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Order Cancellation

**Requirement:**
System must cancel orders with confirmation waiting to prevent stale orders from executing.

**Acceptance Criteria:**
- [ ] Order cancellation uses CLOB API: `DELETE https://clob.polymarket.com/api/orders/{order_id}`
- [ ] Cancellation request is signed with private key
- [ ] Cancellation confirmation waits for API response
- [ ] Cancellation timeout is 5 seconds (configurable)
- [ ] Failed cancellations are retried with exponential backoff (1s, 2s, 4s max)
- [ ] Cancellation details logged to audit channel
- [ ] Cancellation failures trigger circuit breaker (risk of unintended execution)
- [ ] Cancellation is non-blocking for parallel order failures (spawned as goroutine)

**Verification:**
```bash
# Test order cancellation
go test ./internal/exchange/polymarket -v -run TestOrderCancellation

# Verify cancellation retry logic
go test ./internal/exchange/polymarket -v -run TestCancellationRetry
```

**Existing Codebase Status:**
- No order cancellation logic
- No CLOB API cancellation endpoint integration

---

## Phase 5: Kalshi Integration (Optional)

**Rationale:** Cross-venue arbitrage requires both exchanges. PROJECT.md marks Kalshi as "out of scope" for Phase 1 — defer until Polymarket single-venue works reliably. Research shows Kalshi uses REST + WebSocket with different auth scheme.

### REQ-5.1: Kalshi REST Client

**Priority:** P3 (Defer to v2+)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Kalshi Integration

**Requirement:**
System must implement Kalshi REST client for order placement, balance queries, and market metadata.

**Acceptance Criteria:**
- [ ] REST client initialized with API key and secret (from environment variables: `KALSHI_API_KEY`, `KALSHI_API_SECRET`)
- [ ] Order submission uses Kalshi REST API endpoints
- [ ] Balance query uses Kalshi REST API endpoints
- [ ] Market metadata query uses Kalshi REST API endpoints
- [ ] API requests are signed per Kalshi auth scheme
- [ ] Rate limiting implemented (Kalshi rate limits TBD from API docs)
- [ ] Request timeout is 10 seconds (configurable)
- [ ] Error handling matches existing Polymarket client pattern

**Verification:**
```bash
# Test Kalshi REST client
go test ./internal/exchange/kalshi -v -run TestKalshiRESTClient
```

**Existing Codebase Status:**
- No Kalshi client implementation
- Environment variables defined but unused
- `internal/exchange/kalshi/client.go` stub exists

---

### REQ-5.2: Kalshi WebSocket Client

**Priority:** P3 (Defer to v2+)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Kalshi Integration

**Requirement:**
System must implement Kalshi WebSocket client for real-time orderbook updates.

**Acceptance Criteria:**
- [ ] WebSocket connection established to Kalshi WebSocket endpoint (URL TBD from API docs)
- [ ] WebSocket authentication uses API key/signature
- [ ] Orderbook updates are parsed from WebSocket messages (format TBD from API docs)
- [ ] Local orderbook state managed (same pattern as Polymarket)
- [ ] `MarketTick` events emitted to `tickChan`
- [ ] WebSocket reconnection with exponential backoff
- [ ] Message format validated (reject malformed messages)

**Verification:**
```bash
# Test Kalshi WebSocket client
go test ./internal/exchange/kalshi -v -run TestKalshiWebSocketClient
```

**Existing Codebase Status:**
- No Kalshi WebSocket implementation
- Polymarket WebSocket pattern can be reused

---

### REQ-5.3: Integration with Cross-Venue Spreader

**Priority:** P3 (Defer to v2+)
**Status:** Not Started
**Feature Source:** SUMMARY.md - Cross-Venue Opportunity Detection

**Requirement:**
System must integrate Kalshi orderbook data with Cross-Venue Spreader strategy for cross-exchange arbitrage detection.

**Acceptance Criteria:**
- [ ] Cross-Venue Spreader consumes `MarketTick` events from both Polymarket and Kalshi
- [ ] Markets are matched by underlying asset (matching logic configurable)
- [ ] Inverted spreads detected between Polymarket and Kalshi markets
- [ ] Opportunities emitted to `oppChan` only if spread > min spread (3.5% from config)
- [ ] Venue-specific differences handled (price decimals, quantity units, settlement times)
- [ ] Cross-venue opportunities include: Polymarket market ID, Kalshi market ID, expected profit, timestamp

**Verification:**
```bash
# Test cross-venue integration
go test ./internal/strategy -v -run TestCrossVenueKalshiIntegration
```

**Existing Codebase Status:**
- Cross-Venue Spreader exists but only handles Polymarket data
- No Kalshi integration yet

---

## Non-Functional Requirements

### NFR-1: Performance

| Metric | Target | Phase |
|--------|--------|-------|
| Orderbook update latency | <50ms (tick receipt → tickChan write) | Phase 2 |
| Opportunity detection latency | <50ms (tickChan read → oppChan write) | Phase 2 |
| Pre-flight check latency | <10ms (opportunity receipt → check completion) | Phase 3 |
| Order submission latency | <100ms (opportunity → API call) | Phase 3 |
| End-to-end execution latency | <300ms (opportunity receipt → fill confirmation) | Phase 3 |
| Parallel submission latency improvement | >50% vs sequential | Phase 4 |
| RPC call latency | <100ms (p95) | Phase 1 |
| WebSocket message processing | <20ms per message (p95) | Phase 2 |

### NFR-2: Reliability

| Requirement | Target |
|-------------|--------|
| Circuit breaker trip latency | <200ms failure detection |
| Automatic reconnection | 5 attempts with exponential backoff |
| Audit log durability | fsync every 100 records or 100ms |
| Configuration reload | Graceful restart required |
| Error logging | All errors with context (no sensitive data) |

### NFR-3: Scalability

| Requirement | Target |
|-------------|--------|
| Concurrent markets | 50+ (configurable) |
| Orders per second | 10+ (configurable) |
| Ticks per second | 1000+ (tickChan buffer) |
| Opportunities per second | 100+ (oppChan buffer) |
| Audit records per second | 10000+ (auditChan buffer) |

### NFR-4: Security

| Requirement | Target |
|-------------|--------|
| Private key storage | Environment variables only (never logged) |
| EIP-155 replay protection | Enabled (chain ID 137) |
| RPC endpoint authentication | TLS required for production |
| API rate limiting | Configurable per endpoint |
| Audit log access | File system permissions (600) |

### NFR-5: Observability

| Requirement | Target |
|-------------|--------|
| Audit log format | JSONL with daily rotation |
| Metrics logged | Latency (p50/p95/p99), success rate, error rate, P&L |
| Circuit breaker events | Trip/recover logged with reason |
| Position tracking | Current exposure, reserved positions logged hourly |
| RPC health | Endpoint status, latency, error rate logged |

## Backtesting Requirements

### BREQ-1: Historical Data Collection

**Priority:** P1 (Must Have)
**Status:** Existing (Gamma API client implemented)

**Requirement:**
System must collect historical tick data from Gamma API for backtesting.

**Acceptance Criteria:**
- [ ] Gamma API client queries historical orderbook snapshots
- [ ] Data stored in JSONL format (one tick per line)
- [ ] Daily file rotation (YYYY-MM-DD-ticks.jsonl)
- [ ] File paths configurable via `config.yaml`
- [ ] Collection rate-limited to respect Gamma API limits
- [ ] Missing data gaps logged

**Verification:**
```bash
# Test historical data collection
go test ./internal/backtest/collector -v -run TestHistoricalDataCollection
```

**Existing Codebase Status:**
- `internal/exchange/polymarket/gamma/client.go` implements Gamma API client
- `internal/backtest/collector/` exists for data collection
- `internal/backtest/storage.go` exists for JSONL storage

---

### BREQ-2: Tick Data Replay

**Priority:** P1 (Must Have)
**Status:** Existing (backtest runner implemented)

**Requirement:**
System must replay historical tick data through strategies for backtesting.

**Acceptance Criteria:**
- [ ] JSONL files loaded sequentially
- [ ] Each tick emitted to `tickChan` with original timestamp
- [ ] Playback speed configurable (real-time vs accelerated)
- [ ] Strategies process ticks as in production
- [ ] Opportunities recorded to backtest results

**Verification:**
```bash
# Test tick replay
go test ./internal/backtest -v -run TestTickReplay
```

**Existing Codebase Status:**
- `internal/backtest/runner.go` implements tick replay
- Backtest CLI exists in `cmd/backtest/main.go`

---

### BREQ-3: Backtest Metrics

**Priority:** P1 (Must Have)
**Status:** Existing (metrics calculation implemented)

**Requirement:**
System must calculate backtest metrics: P&L, win rate, max drawdown, Sharpe ratio.

**Acceptance Criteria:**
- [ ] P&L calculated per trade and cumulative
- [ ] Win rate = (winning trades / total trades) * 100
- [ ] Max drawdown = max percentage drop from peak
- [ ] Sharpe ratio = (mean return / std dev) * sqrt(252) (annualized)
- [ ] Metrics exported to CSV for analysis

**Verification:**
```bash
# Test backtest metrics
go test ./internal/backtest -v -run TestBacktestMetrics
```

**Existing Codebase Status:**
- `internal/backtest/runner.go` calculates metrics
- CSV export implemented
- Slippage and fill models implemented

---

## Constraints

### Technical Constraints

1. **Go Version:** Go 1.25.0 or later
2. **Dependencies:**
   - go-ethereum v1.16.8+ (existing, upgrade to v1.15.10+ recommended)
   - vmihailenco/msgpack/v5 v5.4.1+ (existing)
   - golang.org/x/net/websocket v0.51.0+ (existing)
   - golang.org/x/sync (for errgroup in Phase 4)
3. **Polygon Network:** Chain ID 137 (Polygon mainnet)
4. **USDC Token:** 0x3c499c542cef5e38bb1c17c33c6... (ERC-20)
5. **MessagePack Protocol:** v5 binary format for Gamma WebSocket

### Performance Constraints

1. **Latency Budget:** <200ms round-trip for order placement and confirmation (circuit breaker threshold)
2. **Concurrent RPC Calls:** Max 20 per endpoint (to avoid rate limiting)
3. **WebSocket Message Rate:** 1000+ ticks/second (tickChan buffer)
4. **Order Execution:** 10+ orders/second (configurable)

### Security Constraints

1. **Private Key Management:** Environment variables only, never logged or serialized
2. **EIP-155 Replay Protection:** Required for all Polygon transactions
3. **EIP-1559 Gas Pricing:** Dynamic fee structure required (no fixed gas prices)
4. **RPC Endpoints:** TLS required for production endpoints
5. **Audit Log Permissions:** 600 (owner read/write only)

### Compatibility Constraints

1. **Existing Architecture:** Must use channel-based data flow (tickChan, oppChan, auditChan)
2. **Exchange Interface:** Must implement `Exchange` interface for all exchange clients
3. **Strategy Interface:** Must implement `Strategy` interface for all strategies
4. **Configuration:** Must load from `config/config.yaml` + environment variables
5. **Audit Logging:** Must use async JSONL logger with daily rotation

### Operational Constraints

1. **Deployment:** Headless operation (no UI/dashboard required)
2. **Infrastructure:** Code optimizations first, VPS/colocation deferred (per PROJECT.md)
3. **Monitoring:** Audit logs only, no external monitoring service required
4. **Persistence:** JSONL files only (no database required)
5. **Backups:** Audit logs must be retained (backup strategy TBD)

## Assumptions

### Phase 1 Assumptions

1. **Polygon RPC Providers:** OnFinality, Chainstack, and dRPC provide suitable endpoints for production (pricing/latency validation needed)
2. **EIP-1559 Gas Fees:** Base fee and priority fee estimation via `eth_feeHistory` is accurate enough for production
3. **Transaction Nonce:** Querying `eth_getTransactionCount` with `pending` block parameter prevents nonce conflicts under concurrent execution
4. **RPC Rate Limits:** 20 concurrent calls per endpoint is within provider limits (configurable for adjustment)

### Phase 2 Assumptions

1. **Gamma API Protocol:** Gamma WebSocket uses MessagePack v5 binary format (current codebase uses it, but official documentation needs verification)
2. **Gamma API Rate Limits:** 5 requests/second limit for historical data (needs verification)
3. **Orderbook Depth:** Top 20 levels per side is sufficient for opportunity detection (configurable)
4. **WebSocket Message Types:** Heartbeat, orderbook update, snapshot, and trade are the only message types (verify during implementation)

### Phase 3 Assumptions

1. **CLOB API vs RPC:** CLOB API is for off-chain limit order placement, RPC is for on-chain settlement (document in implementation)
2. **Pre-Flight Check Latency:** 10 seconds timeout for RPC queries is sufficient for all safety checks
3. **Position Reservation:** Two-phase commit (reserve pre-execution, reconcile post-execution) prevents overestimation
4. **Order Timeout:** 30 seconds timeout for Polymarket order confirmation (matches config)

### Phase 4 Assumptions

1. **Parallel Submission Benefit:** Concurrent order placement reduces exposure risk from >5% to <1% (measure in production)
2. **Partial Fill Frequency:** Partial fills are rare but hedge orders must execute within 100ms to prevent unhedged exposure
3. **Order Cancellation:** CLOB API supports order cancellation with confirmation (verify during implementation)
4. **Errgroup Coordination:** `golang.org/x/sync/errgroup` provides sufficient error coordination for parallel submissions

### Phase 5 Assumptions

1. **Kalshi API:** Kalshi provides REST + WebSocket APIs with similar patterns to Polymarket (authentication differs)
2. **Market Matching:** Markets can be matched by question text or underlying asset (matching logic configurable)
3. **Cross-Venue Arbitrage:** Inverted spreads between Polymarket and Kalshi occur frequently enough for profitable arbitrage (validate in production)

### General Assumptions

1. **Market Liquidity:** Sufficient liquidity exists on Polymarket for arbitrage opportunities to be fillable
2. **Network Latency:** Direct RPC connection provides <50ms latency (vs 500ms for CLOB API middleware)
3. **Transaction Gas Fees:** Gas fees on Polygon are low enough (<$0.10 per transaction) to not erode arbitrage profits
4. **Backtest Fidelity:** Historical Gamma API data accurately represents live orderbook conditions (validate during backtesting)
5. **Sub-100ms Latency:** FPGA/kernel bypass not required for profitable arbitrage (measure in production, defer if insufficient)

## Dependencies

### Phase 1 Dependencies

**Internal:**
- None (foundational phase)

**External:**
- go-ethereum v1.15.10+ (EVM client)
- Polygon RPC endpoints (production providers: OnFinality, Chainstack, dRPC)
- USDC contract on Polygon (0x3c499c542cef5e38bb1c17c33c6...)

**Existing Codebase:**
- `internal/execution/signer.go` (EIP-155 signing logic)

### Phase 2 Dependencies

**Internal:**
- Phase 1 (RPC infrastructure not directly required for orderbook, but needed for later phases)

**External:**
- Gamma WebSocket API (wss://gamma-api.polymarket.com)
- vmihailenco/msgpack/v5 v5.4.1+ (existing)
- golang.org/x/net/websocket v0.51.0+ (existing)

**Existing Codebase:**
- `internal/exchange/polymarket/client.go` (WebSocket connection)
- `internal/strategy/dutch_book_scanner.go` (strategy)
- `internal/strategy/cross_venue_spreader.go` (strategy)

### Phase 3 Dependencies

**Internal:**
- Phase 1 (RPC infrastructure required for transaction broadcast and receipt monitoring)
- Phase 2 (orderbook data required for opportunity detection)

**External:**
- Polymarket CLOB API (https://clob.polymarket.com/api/orders)
- Phase 1 external dependencies

**Existing Codebase:**
- `internal/risk/circuit_breaker.go` (circuit breaker)
- `internal/risk/position_tracker.go` (position tracker)
- `internal/audit/logger.go` (async JSONL logger)

### Phase 4 Dependencies

**Internal:**
- Phase 1 (RPC infrastructure)
- Phase 2 (orderbook data)
- Phase 3 (baseline execution manager)

**External:**
- golang.org/x/sync (for errgroup)
- Phase 1-3 external dependencies

**Existing Codebase:**
- Phase 3 execution manager (to be enhanced)

### Phase 5 Dependencies

**Internal:**
- Phase 2 (orderbook data pattern reusable)
- Phase 3 (execution manager pattern reusable)

**External:**
- Kalshi REST API (endpoints TBD)
- Kalshi WebSocket API (endpoints TBD)
- Phase 2 external dependencies (WebSocket pattern)

**Existing Codebase:**
- `internal/strategy/cross_venue_spreader.go` (to be enhanced)
- `internal/exchange/kalshi/client.go` (stub exists)

## Risk Register

### Technical Risks

| Risk | Likelihood | Impact | Mitigation |
|------|------------|--------|------------|
| Gamma API MessagePack protocol not official | Medium | High | Verify during Phase 2 planning; fallback to JSON if needed |
| RPC endpoint rate limiting | Medium | High | Implement connection pooling with 3-5 endpoints; rotate on 429 errors |
| Transaction nonce conflicts under concurrency | Medium | High | Query `eth_getTransactionCount` with `pending` block; implement error handling |
| Gas price spikes causing transaction delays | Low | Medium | Use `eth_feeHistory` for dynamic pricing; implement gas escalation for urgent transactions |
| WebSocket connection instability | Medium | Medium | Implement reconnection with exponential backoff; detect and report gaps |
| Partial fill hedge order failure | Low | High | Implement hedge order with same safety checks; trigger circuit breaker on failure |

### Operational Risks

| Risk | Likelihood | Impact | Mitigation |
|------|------------|--------|------------|
| Insufficient market liquidity for fills | Low | Medium | Validate during backtesting; implement fill rate monitoring |
| Arbitrage opportunities disappear before execution | High | High | Optimize for sub-100ms latency; use FPGA only if Go insufficient |
| Polymarket CLOB API downtime | Low | Medium | Implement circuit breaker; monitor API status |
| Configuration errors causing invalid orders | Low | High | Implement pre-flight validation; dry-run mode for testing |
| Audit log rotation causing data loss | Low | Medium | Implement backup strategy; monitor disk space |

### Security Risks

| Risk | Likelihood | Impact | Mitigation |
|------|------------|--------|------------|
| Private key exposure in logs | Low | Critical | Never log private keys; use generic error messages; audit log access (600) |
| Replay attacks on transactions | Low | High | EIP-155 replay protection enforced (chain ID 137) |
| RPC endpoint MITM attacks | Low | Medium | TLS required for production endpoints |
| API key compromise | Low | Medium | Use environment variables only; rotate keys quarterly |

### Business Risks

| Risk | Likelihood | Impact | Mitigation |
|------|------------|--------|------------|
| Arbitrage profitability < gas fees | Low | High | Validate during backtesting; implement min spread filter (3.5%) |
| Competition increases latency advantage erodes | High | High | Optimize for sub-100ms latency; consider FPGA if needed |
| Polymarket/Kalshi policy changes | Low | Medium | Monitor platform announcements; build flexibility for API changes |

## Success Criteria

### Phase 1 Success

- [ ] Polygon RPC client pool operational with 3-5 endpoints
- [ ] EIP-1559 transactions constructed and broadcast successfully
- [ ] USDC balance queries return accurate data
- [ ] Transaction receipts monitored with timeout handling
- [ ] RPC errors classified and logged correctly
- [ ] All unit tests pass (80%+ coverage)

### Phase 2 Success

- [ ] Gamma WebSocket MessagePack parsing operational
- [ ] Local orderbook state maintained accurately
- [ ] Orderbook snapshots and gaps handled correctly
- [ ] `MarketTick` events emitted to `tickChan`
- [ ] Dutch Book Scanner detects opportunities from real data
- [ ] Cross-Venue Spreader detects opportunities from real data
- [ ] All unit tests pass (80%+ coverage)

### Phase 3 Success

- [ ] Pre-flight safety checks operational (circuit breaker, position limits, balance)
- [ ] Orders submitted to Polymarket CLOB API successfully
- [ ] Position reservation and reconciliation working
- [ ] Latency and failure recording operational
- [ ] Execution manager integrated with Circuit Breaker and Position Tracker
- [ ] `cmd/loki-arb/main.go` wires all components correctly
- [ ] End-to-end test: opportunity → order → audit log
- [ ] All integration tests pass

### Phase 4 Success

- [ ] Parallel order submission reduces latency by >50% vs sequential
- [ ] Fill detection via transaction receipts operational
- [ ] Hedge orders executed on partial fills
- [ ] Position reconciliation accurate
- [ ] Order cancellation with confirmation working
- [ ] Exposure risk reduced from >5% (sequential) to <1% (parallel)
- [ ] All performance benchmarks met

### Phase 5 Success

- [ ] Kalshi REST client operational
- [ ] Kalshi WebSocket client operational
- [ ] Cross-Venue Spreader detects opportunities between Polymarket and Kalshi
- [ ] Cross-venue execution manager handles both exchanges
- [ ] Cross-venue arbitrage profitable in backtesting

### Overall MVP Success

- [ ] Dutch Book arbitrage operational on Polymarket
- [ ] End-to-end latency <300ms (opportunity receipt → fill confirmation)
- [ ] P&L positive over 30-day backtesting period
- [ ] Circuit breaker prevents catastrophic losses
- [ ] Audit logs provide complete execution history
- [ ] System runs headlessly for 7+ days without manual intervention

## Traceability

| Requirement | Phase | Status |
|-------------|-------|--------|
| REQ-1.1 | Phase 1 | Pending |
| REQ-1.2 | Phase 1 | Pending |
| REQ-1.3 | Phase 1 | Pending |
| REQ-1.4 | Phase 1 | Pending |
| REQ-1.5 | Phase 1 | Pending |
| REQ-1.6 | Phase 1 | Pending |
| REQ-2.1 | Phase 2 | Pending |
| REQ-2.2 | Phase 2 | Pending |
| REQ-2.3 | Phase 2 | Pending |
| REQ-2.4 | Phase 2 | Pending |
| REQ-2.5 | Phase 2 | Pending |
| REQ-2.6 | Phase 2 | Pending |
| REQ-3.1 | Phase 3 | Pending |
| REQ-3.2 | Phase 3 | Pending |
| REQ-3.3 | Phase 3 | Pending |
| REQ-3.4 | Phase 3 | Pending |
| REQ-3.5 | Phase 3 | Pending |
| REQ-3.6 | Phase 3 | Pending |
| REQ-4.1 | Phase 4 | Pending |
| REQ-4.2 | Phase 4 | Pending |
| REQ-4.3 | Phase 4 | Pending |
| REQ-4.4 | Phase 4 | Pending |
| REQ-4.5 | Phase 4 | Pending |
| REQ-5.1 | Phase 5 | Pending |
| REQ-5.2 | Phase 5 | Pending |
| REQ-5.3 | Phase 5 | Pending |

## Notes

### Existing Codebase Fulfillment

The following requirements are **already fulfilled** by existing codebase:

**Phase 1:**
- REQ-1.2 (Partial): EIP-155 transaction signing exists in `internal/execution/signer.go`

**Phase 2:**
- REQ-2.1 (Partial): WebSocket connection exists in `internal/exchange/polymarket/client.go`
- REQ-2.2 (Partial): MessagePack v5.4.1 in use
- REQ-2.5: Dutch Book Scanner exists and implemented in `internal/strategy/dutch_book_scanner.go`
- REQ-2.6: Cross-Venue Spreader exists and implemented in `internal/strategy/cross_venue_spreader.go`

**Phase 3:**
- REQ-3.1 (Partial): Circuit Breaker exists in `internal/risk/circuit_breaker.go`
- REQ-3.1 (Partial): Position Tracker exists in `internal/risk/position_tracker.go`
- REQ-3.5 (Partial): Audit logger exists in `internal/audit/logger.go`

**Backtesting:**
- BREQ-1: Historical data collection exists in `internal/backtest/collector/`
- BREQ-2: Tick replay exists in `internal/backtest/runner.go`
- BREQ-3: Metrics calculation exists in `internal/backtest/runner.go`

### Known Issues from PROJECT.md

The following PROJECT.md Active items are addressed by these requirements:

1. **Real-time orderbook parsing from Gamma WebSocket** → REQ-2.1, REQ-2.2
2. **Direct Polygon RPC connection** → REQ-1.1 (RPC client pool)
3. **Polygon transaction construction and signing** → REQ-1.2 (construction), existing signer
4. **Transaction broadcast to Polygon blockchain** → REQ-1.3
5. **Transaction confirmation monitoring** → REQ-1.5
6. **USDC balance query via Polygon RPC** → REQ-1.4
7. **Market metadata query via Gamma API** → REQ-2.3 (snapshot handling)
8. **Fill detection and position reconciliation** → REQ-3.3, REQ-4.2, REQ-4.4
9. **Entry point integration** → REQ-3.6
10. **Execution manager for order lifecycle management** → REQ-3.1-3.5
11. **Latency metrics and monitoring** → REQ-3.4

---

**Document Version:** 1.1
**Status:** Roadmap Created
**Last Updated:** 2026-03-03
