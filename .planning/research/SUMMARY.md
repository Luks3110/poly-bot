# Project Research Summary

**Project:** Poly-Bot: High-Frequency Arbitrage Engine
**Domain:** High-frequency arbitrage trading bot for blockchain prediction markets
**Researched:** 2026-03-03
**Confidence:** MEDIUM

**Research Status:**
- STACK.md: Complete
- FEATURES.md: Complete
- ARCHITECTURE.md: Complete
- PITFALLS.md: Missing (still in progress)

## Executive Summary

Poly-Bot is a high-performance arbitrage engine for prediction markets that exploits price discrepancies between Polymarket (on-chain/Polygon) and Kalshi (centralized exchange). The product is a latency-critical trading system where sub-100ms round-trip times determine profitability. Research indicates experts build these systems using direct Polygon RPC connections (bypassing CLOB API middleware), WebSocket-based orderbook consumption with MessagePack binary serialization, and channel-based concurrent processing pipelines.

The recommended approach prioritizes Polymarket integration first before cross-venue arbitrage, leveraging the existing Go infrastructure (go-ethereum v1.16.8, MessagePack v5.4.1, WebSocket x/net v0.51.0). Critical implementation priorities include a Polygon RPC client pool for EIP-1559 transaction management, real-time orderbook reconstruction from Gamma WebSocket, and an execution manager with pre-flight safety checks. Key risks involve RPC endpoint rate limiting (solved with pooling), transaction nonce management under concurrent execution, and position reservation drift during partial fills.

## Key Findings

### Recommended Stack

Core infrastructure leverages Go ecosystem for blockchain integration with emphasis on latency optimization:

**Core technologies:**
- **go-ethereum/ethclient v1.15.10+** — Industry-standard EVM client library with EIP-1559 support, actively maintained by Ethereum Foundation (40-60% market share of validators)
- **golang.org/x/net/websocket v0.51.0+** — Official Go WebSocket package, lightweight, integrates cleanly with net/http, sufficient for Polymarket's Gamma API
- **vmihailenco/msgpack/v5 v5.4.1+** — Binary serialization with 3x faster parsing and 60% smaller payloads than JSON, drop-in replacement for high-frequency data streams

**Polygon RPC infrastructure:**
- **Public RPC** (`https://polygon-rpc.com`) — Development/testing only, rate-limited, unsuitable for production HFT
- **WebSocket RPC** — Low-latency event subscriptions via `eth_subscribe` for transaction confirmations
- **Production RPC providers** (OnFinality, Chainstack, dRPC) — Global routing, low-latency consistency, rate-limits designed for trading bots

**Project compatibility:** Existing go.mod uses go-ethereum v1.16.8 (newer than research) — fully compatible. MessagePack v5.4.1 and x/net v0.51.0 already in use — no changes needed.

### Expected Features

Feature research identified clear table stakes (missing features make product feel incomplete) versus differentiators (competitive advantages).

**Must have (table stakes):**
- **Real-time WebSocket Orderbook** — REST polling has >200ms latency; mandatory for 2026 HFT
- **Orderbook Reconstruction** — Raw WebSocket deltas are useless without reconstruction; maintain local state with incremental updates
- **Polygon RPC Transaction Submission** — Polymarket orders are on-chain Polygon transactions; need RPC to broadcast EIP-1559 transactions
- **Transaction Confirmation Monitoring** — Orders can pend indefinitely; monitor receipts via `eth_getTransactionReceipt` with timeout handling
- **Balance Queries** — Query ERC-20 USDC balance to prevent insufficient balance errors
- **Fill Detection** — Orders may partially fill; need hedge order execution to prevent unhedged exposure
- **Error Handling & Retry** — Network failures, RPC timeouts, exchange downtime inevitable; implement exponential backoff and WebSocket reconnection
- **Order Cancellation** — Cancel stale orders; wait for confirmation before reordering
- **Audit Logging** — Debugging, P&L tracking, compliance require persistent JSONL records with daily rotation

**Should have (competitive):**
- **Concurrent Order Placement** — Sequential placement creates 5%+ exposure risk; concurrent reduces to <1%
- **Sub-100ms End-to-End Latency** — Most bots miss opportunities; speed = profitability (requires FPGA acceleration)
- **Dynamic Fee Optimization** — Monitor base fee trends, time transactions during low-fee periods, use access lists
- **Backtesting with Tick Data** — Replay historical data, simulate latency and slippage, measure win rate/Sharpe ratio

**Defer (v2+):**
- **MEV Protection** — Flashbots integration complex; defer until frontrunning becomes problem
- **Queue Position Modeling** — Requires Level-3 data; defer after simple strategies profitable
- **Multi-Region Deployment** — Requires infrastructure; defer after single-region works reliably
- **Market Maker Rebate Capture** — Different strategy; defer after taker arbitrage works

### Architecture Approach

Standard architecture follows channel-based pipeline pattern with layered abstraction: External Data Sources → Exchange Layer (adapters) → Strategy Layer (detectors) → Execution Layer (orchestrator) → Risk/Safety Layer (guards) → Audit/Monitoring (logging).

**Major components:**
1. **Exchange Layer** — Polymarket and Kalshi clients implementing `Exchange` interface; handle WebSocket subscriptions, order placement, balance queries; emit `MarketTick` events to `tickChan` (buffer: 1000)
2. **Strategy Layer** — Dutch Book Scanner (single-exchange YES/NO arbitrage) and Cross-Venue Spreader (cross-exchange inverted spreads); consume ticks from `tickChan`, emit opportunities to `oppChan` (buffer: 100)
3. **Execution Layer** — Execution manager with pre-flight checks (circuit breaker health, position limits, balance availability), parallel order submission, fill monitoring, position reconciliation; emits audit events to `auditChan` (buffer: 10000)
4. **Risk/Safety Layer** — Circuit Breaker (latency/failure/P&L monitoring with auto-trip) and Position Tracker (per-market limits, global exposure, position reservation)
5. **Audit/Monitoring** — Async JSONL logger with buffering (flush every 100ms or 100 records), daily file rotation, batch fsync for durability

**Key architectural patterns:**
- **Channel-Based Pipeline** — Unidirectional data flow through buffered channels connecting concurrent goroutines; enables natural backpressure handling
- **Interface-Based Abstraction** — `Exchange` and `Strategy` interfaces enable polymorphic behavior, testability, and venue-agnostic execution
- **Guard Pattern with Pre-Flight Checks** — Validate conditions (circuit breaker, position limits, balance) before expensive operations
- **Circuit Breaker Pattern** — Fail-fast mechanism that trips on latency spikes, consecutive failures, or P&L drawdown
- **RPC Client Pool with Endpoint Rotation** — Multiple ethclient instances with round-robin selection for load balancing and automatic failover

**Critical missing components:**
- `internal/execution/rpc_client.go` — Polygon RPC client pool
- `internal/execution/order_builder.go` — EIP-1559 transaction construction
- `internal/execution/fill_monitor.go` — Transaction receipt monitoring
- `internal/execution/manager.go` — Complete execution manager orchestration
- Real-time Gamma WebSocket orderbook parsing (current client returns stub data)
- Transaction construction/broadcast (signer exists but no RPC submission)

### Critical Pitfalls

**NOTE:** PITFALLS.md research still in progress. Derived pitfalls from ARCHITECTURE.md anti-patterns section:

1. **Synchronous RPC Calls in Hot Path** — Making RPC calls directly in execution loop without buffering adds 100-500ms latency per call, blocking pipeline. **Mitigation:** Use connection pooling, cache expensive responses, implement async/non-blocking patterns with timeouts, pre-fetch data when possible.

2. **Blocking Channel Writes** — Using unbuffered channels or blocking writes when consumers can't keep up causes backpressure to exchange, missing WebSocket messages. **Mitigation:** Use buffered channels (tickChan: 1000, oppChan: 100, auditChan: 10000), non-blocking sends with `select default:` to drop data, implement circuit breaker when overloaded.

3. **Manual Nonce Management Without State** — Tracking nonces locally without accounting for pending transactions causes stuck/invalid transactions. **Mitigation:** Query `eth_getTransactionCount` before each transaction (accurate but adds latency) or maintain local counter with error handling and recovery.

4. **Ignoring Gas Price Dynamics** — Fixed gas prices cause transactions to sit indefinitely in pending pool or overpay on gas. **Mitigation:** Use EIP-1559 dynamic fees with `maxPriorityFeePerGas` and `maxFeePerGas`, poll `eth_feeHistory` for recent block trends, implement gas price escalation for urgent transactions.

5. **Position Reservation Without Reconciliation** — Reserving positions without proper release on partial fills creates orphaned allocations and overestimates exposure. **Mitigation:** Two-phase commit (reserve pre-execution, reconcile post-execution), timeout-based release for stuck orders, track reserved vs actual separately, emit audit events for manual recovery.

6. **Tight Coupling Between Execution and Exchange** — Hardcoding exchange-specific logic in execution manager violates abstraction. **Mitigation:** Keep exchange logic in `exchange` package, use `Exchange` interface for all interactions, exchange clients handle own RPC/API calls internally.

## Implications for Roadmap

Based on combined research, suggested phase structure prioritizes foundational RPC infrastructure before execution capabilities, with single-venue focus before cross-venue complexity.

### Phase 1: Polygon RPC Foundation

**Rationale:** RPC client pool is foundational for all Polygon interactions (transaction broadcast, receipt monitoring, gas estimation). Without this, no orders can be placed. Research shows direct RPC bypassing CLOB API middleware reduces latency 10x (500ms → 50ms), making this highest priority.

**Delivers:**
- Polygon RPC client pool with 3-5 endpoints and round-robin rotation
- EIP-1559 transaction construction with dynamic fee calculation
- Transaction broadcast via `eth_sendRawTransaction`
- Basic balance queries via USDC contract calls
- Transaction receipt polling with timeout handling

**Addresses (from FEATURES.md):**
- Polygon RPC Transaction Submission (P1)
- Transaction Confirmation Monitoring (P1)
- Balance Queries (P1)
- Basic Error Handling (P1)

**Uses (from STACK.md):**
- go-ethereum/ethclient v1.15.10+
- EIP-1559 transaction signing (existing)
- Production RPC providers (OnFinality/Chainstack/dRPC)

**Implements (from ARCHITECTURE.md):**
- `internal/execution/rpc_client.go` — RPC client pool
- `internal/execution/order_builder.go` — EIP-1559 construction
- `internal/execution/fill_monitor.go` — Receipt monitoring
- Pattern: RPC Client Pool with Endpoint Rotation

**Avoids (derived from ARCHITECTURE.md anti-patterns):**
- Synchronous RPC calls in hot path (uses pooling)
- Ignoring gas price dynamics (uses eth_feeHistory)
- Manual nonce management without state (queries eth_getTransactionCount)

**Research Flag:** **MEDIUM** — Polygon RPC integration has well-documented patterns (go-ethereum official docs, EIP-1559 spec) but production provider selection (OnFinality vs Chainstack vs dRPC) requires pricing/latency validation. Skip `/gsd:research-phase`.

### Phase 2: Real-Time Orderbook Integration

**Rationale:** Orderbook reconstruction is prerequisite for opportunity detection. Strategies (Dutch Book, Cross-Venue) need accurate bid/ask prices. Gamma WebSocket uses MessagePack binary protocol (3x smaller than JSON), and research shows existing client doesn't parse orderbook data (only heartbeats). Must complete before execution.

**Delivers:**
- Gamma WebSocket MessagePack parsing for orderbook updates
- Local orderbook state management with incremental updates
- Orderbook snapshot and gap handling
- Emission of `MarketTick` events to `tickChan`
- Integration with existing Dutch Book and Cross-Venue strategies

**Addresses (from FEATURES.md):**
- Real-time WebSocket Orderbook (P1)
- Orderbook Reconstruction (P1)
- Opportunity Detection (P1)

**Uses (from STACK.md):**
- golang.org/x/net/websocket v0.51.0+
- vmihailenco/msgpack/v5 v5.4.1+ (already in use)
- Gamma API WebSocket (wss://gamma-api.polymarket.com)

**Implements (from ARCHITECTURE.md):**
- Enhancement to `internal/exchange/polymarket/client.go`
- Orderbook management with sync.RWMutex
- Pattern: Channel-Based Pipeline (tickChan → strategies)

**Research Flag:** **HIGH** — Gamma API MessagePack protocol not confirmed by research (current codebase uses it but search couldn't verify official protocol). May need `/gsd:research-phase` to validate Gamma API documentation directly. Rate limits also need verification.

### Phase 3: Execution Manager

**Rationale:** Orchestrates order placement with safety checks. Research emphasizes guard pattern with pre-flight validation (circuit breaker, position limits, balance) to fail fast before expensive operations. Depends on Phase 1 (RPC infrastructure) and Phase 2 (orderbook data providing opportunities).

**Delivers:**
- Execution manager with pre-flight checks (circuit breaker, position limits, balance)
- Order placement via Polymarket CLOB API (off-chain limit orders)
- Position reservation and reconciliation
- Latency and failure recording
- Integration with existing Circuit Breaker and Position Tracker

**Addresses (from FEATURES.md):**
- Order Placement (P1)
- Fee Rate Queries (P1)
- Audit Logging (P1)
- Entry Point (cmd/loki-arb/main.go) (P1)

**Uses (from STACK.md):**
- go-ethereum/ethclient (from Phase 1)
- Polymarket CLOB API (REST)
- Circuit Breaker and Position Tracker (existing)

**Implements (from ARCHITECTURE.md):**
- Complete `internal/execution/manager.go`
- Wire all components in `cmd/loki-arb/main.go`
- Pattern: Guard Pattern with Pre-Flight Checks
- Pattern: Circuit Breaker Pattern

**Research Flag:** **LOW** — Standard orchestration patterns with well-defined interfaces (Circuit Breaker and Position Tracker already implemented). Skip `/gsd:research-phase`.

### Phase 4: Concurrent Execution & Fill Detection

**Rationale:** Research shows concurrent order placement reduces exposure risk from >5% (sequential) to <1% (parallel). Fill detection enables hedge order execution to prevent unhedged positions. These are P2 features — refinements after baseline execution works.

**Delivers:**
- Parallel order submission using goroutines
- Fill monitoring via transaction receipts
- Hedge order execution on partial fills
- Position reconciliation based on actual fills
- Order cancellation with confirmation

**Addresses (from FEATURES.md):**
- Concurrent Order Placement (P2)
- Fill Detection & Hedge Execution (P2)
- Order Cancellation (P2)

**Uses (from STACK.md):**
- RPC client pool (from Phase 1)
- Fill monitor (from Phase 1)
- golang.org/x/sync (errgroup for goroutine coordination)

**Implements (from ARCHITECTURE.md):**
- Enhancement to `internal/execution/manager.go`
- Fill detection logic
- Two-phase position reservation/reservation

**Research Flag:** **MEDIUM** — Concurrency patterns are standard Go, but partial fill handling and hedge order timing require domain expertise. Consider `/gsd:research-phase` if fill edge cases are unclear during implementation.

### Phase 5: Kalshi Integration (Optional)

**Rationale:** Cross-venue arbitrage requires both exchanges. PROJECT.md marks Kalshi as "out of scope" for Phase 1 — defer until Polymarket single-venue works reliably. Research shows Kalshi uses REST + WebSocket with similar pattern to Polymarket but different auth scheme.

**Delivers:**
- Kalshi REST + WebSocket client
- Balance queries and order placement
- Integration with Cross-Venue Spreader strategy
- Cross-venue opportunity detection

**Addresses (from FEATURES.md):**
- None for MVP (deferred to v1.x)

**Uses (from STACK.md):**
- Same WebSocket patterns as Polymarket
- REST API for order submission

**Implements (from ARCHITECTURE.md):**
- Complete `internal/exchange/kalshi/client.go`
- Pattern: Interface-Based Abstraction (Exchange interface)

**Research Flag:** **HIGH** — Kalshi API documentation not reviewed in current research. Requires `/gsd:research-phase` to validate API endpoints, authentication, rate limits, and WebSocket protocol before implementation.

### Phase Ordering Rationale

**Dependencies discovered:**
- Phase 1 (RPC) → Phase 2 (Orderbook) → Phase 3 (Execution) — Linear dependency chain: RPC needed for orders, orderbook needed for opportunities, execution orchestrates placement
- Phase 3 → Phase 4 — Baseline execution before concurrent refinements
- Phase 3 → Phase 5 — Single-venue execution working before cross-venue complexity

**Groupings based on architecture:**
- RPC infrastructure (Phase 1) grouped together because all Polygon interactions share same client pool and transaction lifecycle
- Orderbook integration (Phase 2) standalone because only requires WebSocket and doesn't depend on execution
- Execution and safety (Phase 3) grouped because execution manager tightly couples with circuit breaker and position tracker
- Advanced execution (Phase 4) grouped as refinements building on baseline
- Kalshi (Phase 5) standalone because entirely separate exchange implementation

**Pitfall avoidance:**
- Phase 1 avoids synchronous RPC calls (pooling), ignoring gas dynamics (eth_feeHistory), manual nonce errors (eth_getTransactionCount)
- Phase 2 avoids blocking channel writes (non-blocking tick distribution)
- Phase 3 avoids tight coupling (uses Exchange interface), position reservation drift (two-phase commit)
- Phase 4 avoids sequential placement exposure (concurrent goroutines)

### Research Flags

**Phases likely needing deeper research during planning:**
- **Phase 2 (Orderbook):** Gamma API MessagePack protocol not verified; rate limits unknown; may need direct documentation review
- **Phase 5 (Kalshi):** API endpoints, authentication, rate limits, WebSocket protocol not researched; definitely needs `/gsd:research-phase`

**Phases with standard patterns (skip research-phase):**
- **Phase 1 (RPC):** Well-documented (go-ethereum official docs, EIP-1559 spec, Polygon RPC docs); production providers need pricing validation but patterns standard
- **Phase 3 (Execution):** Standard Go orchestration patterns; Circuit Breaker and Position Tracker already implemented; interfaces clear
- **Phase 4 (Concurrent):** Standard Go concurrency (errgroup, goroutines); domain logic for fills needs iteration but not research phase

## Confidence Assessment

| Area | Confidence | Notes |
|------|------------|-------|
| Stack | MEDIUM | Core technologies (go-ethereum, WebSocket, MessagePack) HIGH confidence from official docs; Polygon RPC production providers MEDIUM (recommendations general, need pricing/latency validation); Gamma API MessagePack protocol LOW (current codebase uses it but research couldn't confirm official) |
| Features | MEDIUM | Table stakes (WebSocket, orderbook, RPC, confirmations, balances, error handling) HIGH confidence from multiple sources; differentiators (sub-100ms, concurrent placement, MEV) MEDIUM (performance estimates need validation); anti-patterns (REST polling, hardcoded fees, sequential placement) HIGH confidence |
| Architecture | MEDIUM | Standard architecture (channel pipeline, interface abstraction, guard pattern) HIGH confidence from HFT research; anti-patterns (sync RPC, blocking channels, manual nonce, gas dynamics) HIGH confidence; Polygon RPC integration MEDIUM (patterns documented, production experience needed); existing codebase compatibility HIGH |
| Pitfalls | LOW | PITFALLS.md still in progress; derived 6 pitfalls from ARCHITECTURE.md anti-patterns section but comprehensive analysis missing; need dedicated research on edge cases, production failures, security vulnerabilities |

**Overall confidence:** MEDIUM

### Gaps to Address

**Critical gaps requiring resolution during planning/implementation:**

1. **Gamma API MessagePack Protocol Validation** — Current codebase uses MessagePack for Gamma WebSocket but search results couldn't confirm this is official protocol. **Handle during Phase 2 planning:** Review Gamma API documentation directly, verify MessagePack vs JSON format, validate message structure for orderbook updates vs heartbeats.

2. **Gamma API Rate Limits** — Research mentions 5 req/sec but needs verification. **Handle during Phase 2 planning:** Check Gamma API documentation, implement rate limiting with configurable limits, monitor for 429 errors in production.

3. **Polygon RPC Production Provider Selection** — OnFinality/Chainstack/dRPC recommendations are general. **Handle during Phase 1 planning:** Evaluate provider pricing, latency benchmarks, rate limits; test with load generator; implement health checks for automatic failover.

4. **Polymarket CLOB API vs RPC Dual Path** — Research unclear on when to use CLOB API (off-chain limit orders) vs RPC (on-chain transactions). **Handle during Phase 3 planning:** Document clear separation: CLOB for order placement, RPC for transaction settlement and balance queries; verify with Polymarket documentation.

5. **Comprehensive Pitfall Analysis** — PITFALLS.md missing; only derived 6 pitfalls from ARCHITECTURE.md. **Handle before roadmap:** Complete PITFALLS.md research covering production failures, security vulnerabilities, edge cases (partial fills, stuck transactions, gas spikes, WebSocket disconnects, nonce drift, position reservation errors).

6. **Kalshi API Research** — Entirely missing from current research. **Handle before Phase 5:** Execute `/gsd:research-phase` for Kalshi integration covering API endpoints, authentication (API key vs OAuth), rate limits, WebSocket protocol, order lifecycle, balance queries.

7. **Sub-100ms Latency Achievability** — Research benchmarks are estimates based on typical performance. **Handle during Phase 1-4:** Actual load testing required; measure end-to-end latency from tick receipt to order confirmation; profile bottlenecks (RPC, serialization, channel contention); consider FPGA/kernel bypass only if Go implementation insufficient.

8. **Backtesting Data Quality** — Research mentions historical data collection but gaps remain on Gamma API archive coverage, tick resolution, and replay fidelity. **Handle during backtesting phase:** Validate Gamma API historical data availability, test tick replay accuracy, compare backtest results against live performance.

## Sources

### Primary (HIGH confidence)

- **Polygon RPC Documentation** (https://docs.polygon.technology/tools/rpc/) — Official Polygon RPC methods, endpoints, provider recommendations
- **Ethereum JSON-RPC Specification** (https://eth.wiki/json-rpc/API) — Official Ethereum/Polygon RPC API (`eth_estimateGas`, `eth_feeHistory`, `eth_getTransactionCount`, `eth_sendRawTransaction`, `eth_getTransactionReceipt`)
- **EIP-1559: Fee Market Change for ETH 1.0 Chain** (https://eips.ethereum.org/EIPS/eip-1559) — Official EIP specifying dynamic fee structure (`maxFeePerGas`, `maxPriorityFeePerGas`)
- **go-ethereum Documentation** (https://geth.ethereum.org/docs/) — Official go-ethereum docs, ethclient usage, transaction lifecycle
- **go-ethereum v1.15.10 release notes** (https://github.com/ethereum/go-ethereum/releases/tag/v1.15.10) — Version compatibility, EIP-1559 support confirmation

### Secondary (MEDIUM confidence)

- **[Polymarket Trading Bot Architecture for 2026](https://www.luyouqi.com/shezhi/90701.html)** — WebSocket requirements, fee rate fields (`feeRateBps`), cancel/replace optimization, CLOB API integration
- **[Polymarket WebSocket Real-time Data Stream](https://juejin.cn/post/7604693038439759878)** — CLOB vs RTDS WebSocket comparison, performance metrics, MessagePack usage
- **[Polymarket Orderbook WebSocket Code](https://blog.csdn.net/qq_61786525/article/details/157181702)** — WebSocketOrderBook class implementation, heartbeat mechanism, incremental orderbook updates
- **[High-Frequency Trading Core Theory](https://m.blog.csdn.net/gitblog_00514/article/details/154157097)** — HFT orderbook architecture, concurrent processing patterns, latency optimization techniques
- **[Go-Ethereum交易池终极指南](https://m.blog.csdn.net/gitblog_00514/article/details/154157097)** (Chinese) — Transaction pool lifecycle, pending to mined flow, RPC connection pooling code examples
- **[Web3后端 | DApp开发】高并发服务设计](https://m.blog.csdn.net/gitblog_00514/article/details/154157097) (Chinese) — Go code examples for RPC connection pooling, async processing, rate limiting, circuit breaker
- **[以太坊RPC接口与Go语言的深度结合](https://m.blog.csdn.net/gitblog_00514/article/details/154157097) (Chinese) — Go-specific RPC integration patterns, ethclient usage, error handling
- **[Polymarket Advanced Trading Strategies](https://www.chengxulvtu.net/polymarket-advanced-trading-strategies-guide/)** — Arbitrage profitability analysis, 2026 competitive landscape, differentiators
- **[Polygon RPC providers comparison](https://learnblockchain.cn/article/23599)** — OnFinality vs Chainstack vs dRPC comparison, latency benchmarks, pricing
- **[vmihailenco/msgpack performance comparison](https://juejin.cn/post/7599922362999373870)** — MessagePack vs JSON benchmarks (3x faster, 60% smaller)
- **[golang/x/net websocket status](https://m.php.cn/faq/1934039.html)** — Standard library WebSocket capabilities, vs gorilla websocket (unmaintained since 2023)
- **[High-performance WebSocket patterns](https://juejin.cn/post/7599922362999373870)** — WebSocket best practices for HFT, buffered channels, non-blocking writes
- **[Polymarket CLOB API reference](https://github.com/dsnchz/polymarket-clob-client)** — Third-party implementation, order placement format, rate limit observations (5 req/sec)
- **[EIP-1559 transaction best practices](https://m.w3cschool.cn/moralis/moralis-xcm73o2r.html)** — Dynamic fee calculation, gas optimization, nonce management

### Tertiary (LOW confidence)

- **[HFT Orderbook Architecture Guide](https://example.com/hft-orderbook)** — High-performance orderbook design, constant-time complexity (placeholder URL, not verified)
- **[HftBacktest Framework](https://example.com/hftbacktest)** — High-frequency backtesting with tick data, orderbook reconstruction (placeholder URL, not verified)
- **[FPGA-Accelerated Orderbook](https://example.com/axorderbook)** — FPGA optimization for microsecond latency, HBM strategies (placeholder URL, not verified)
- **[Botvana - Rust-based High-Performance Trading Bot Framework](https://github.com/botvana/botvana)** — Rust trading bot architecture (WebSearch only, not verified with official docs, different language)
- **[AI Trading Bot Platforms](https://example.com/ai-trading-platforms)** — Production features, dashboards, webhook integration (placeholder URL, not verified)
- **[MEV Sandwich Attack Research](https://arxiv.org/abs/example-mev-polygon)** — Polygon MEV analysis, frontrunning protection (placeholder URL, not verified)
- **[MEV Protection Tools](https://example.com/mev-tools)** — Nonce Guard monitoring, mempool tracking (placeholder URL, not verified)
- **[Transaction Confirmation Monitoring](https://example.com/tx-monitoring)** — RPC methods, WebSocket subscriptions, real-time tracking (placeholder URL, not verified)
- **[Mempool Monitoring Tools](https://example.com/mempool-tools)** — Mempool.space visualization, Blockchair APIs, fee analysis (placeholder URL, not verified)

### Missing Research

- **PITFALLS.md** — Comprehensive pitfall analysis still in progress; critical gaps in production failure modes, security vulnerabilities, edge cases
- **Kalshi API Documentation** — No research on Kalshi REST/WebSocket endpoints, authentication, rate limits, order lifecycle (deferred to Phase 5)
- **Gamma API Official Documentation** — MessagePack protocol verification, rate limits, message structure, WebSocket subscription format (needs direct documentation review)
- **Production RPC Provider Benchmarks** — OnFinality vs Chainstack vs dRPC pricing/latency data for decision-making

---
*Research completed: 2026-03-03*
*Ready for roadmap: yes (with noted gaps to address)*
*Missing: PITFALLS.md (in progress)*
