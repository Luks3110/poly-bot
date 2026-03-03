# Poly-Bot: High-Frequency Arbitrage Engine

## What This Is

High-performance arbitrage bot for prediction markets that exploits price discrepancies between Polymarket (on-chain/Polygon) and Kalshi (centralized exchange). Optimized for sub-100ms arbitrage windows using direct blockchain connections, binary serialization, and async processing.

## Core Value

Execute profitable arbitrages within 100-300ms windows before prices converge. Speed is the only edge — latency >200ms means lost opportunity.

## Requirements

### Validated

- ✓ Exchange client interface and stubs — existing
- ✓ WebSocket connection to Gamma API — existing
- ✓ MessagePack serialization — existing
- ✓ EIP-155/EIP-1559 transaction signer — existing
- ✓ Dutch Book Scanner strategy — existing
- ✓ Cross-Venue Spreader strategy — existing
- ✓ Position tracking (risk module) — existing
- ✓ Circuit breaker (latency/failures/drawdown) — existing
- ✓ Async JSONL audit logging — existing
- ✓ Backtesting framework — existing
- ✓ Gamma API client for historical data — existing

### Active

- [ ] Real-time orderbook parsing from Gamma WebSocket
- [ ] Direct Polygon RPC connection (bypass CLOB API middleware)
- [ ] Polygon transaction construction and signing for limit orders
- [ ] Transaction broadcast to Polygon blockchain
- [ ] Transaction confirmation monitoring
- [ ] USDC balance query via Polygon RPC
- [ ] Market metadata query via Gamma API
- [ ] Fill detection and position reconciliation
- [ ] Entry point (cmd/loki-arb/main.go) integration
- [ ] Execution manager for order lifecycle management
- [ ] Latency metrics and monitoring

### Out of Scope

- [Kalshi exchange integration] — Defer to Phase 2+, focus on Polymarket first
- [Kalshi WebSocket API] — Not starting with cross-venue arb
- [Colocation/VPS setup] — Code optimizations first, infrastructure later
- [UI/dashboard] — Bot runs headless, logs to JSONL
- [Market making] — Arbitrage only, not providing liquidity

## Context

**Technical Environment:**
- Go 1.25.0
- Polygon mainnet (chain ID 137)
- Gamma WebSocket API for orderbook: wss://gamma-api.polymarket.com
- Polymarket CLOB API (to be bypassed): https://clob.polymarket.com/api/orders
- Direct Polygon RPC: configured via POLY_RPC_URL env var
- USDC token (0x3c499c542cef5e38bb1c17c33c6... on Polygon)

**Existing Architecture:**
- Channel-based data flow: tickChan (1000) → Strategies → oppChan (100) → Execution Manager → auditChan (10000)
- Concurrent WebSocket consumption (100ms intervals)
- sync.RWMutex for read-heavy shared state (price tracking)
- sync.Mutex for write-heavy state (audit buffer)
- Context-based cancellation propagation

**Key Insight from Article:**
WebSocket != WebSocket — protocol is same, architecture makes the difference. Public API adds 500ms latency; direct RPC is 50ms (10x faster). Article shows bots using:
1. Direct blockchain connection (bypass API middleware)
2. MessagePack (3x smaller than JSON)
3. Async parallel processing
4. VPS colocation (same datacenter as RPC)
5. Persistent connections
6. Delta updates only
7. Parallel task execution

**Known Issues to Address:**
- `handleMessage` only handles "heartbeat" type, doesn't parse orderbook data
- `PlaceOrder` uses CLOB API placeholder, doesn't submit to blockchain
- `GetBalance` returns mock data
- `GetMarket` returns mock data
- No Polygon RPC client yet
- No transaction construction for limit orders on Polygon

## Constraints

- **Performance**: Must achieve sub-200ms round-trip for order placement and confirmation
- **Compatibility**: Must work with existing channel architecture (tickChan, oppChan, auditChan)
- **Security**: Private keys never logged, EIP-155 replay protection required
- **EIP-1559**: Use dynamic fee structure for Polygon gas pricing
- **Gas optimization**: Limit orders on Polymarket CLOB, not market orders
- **Protocol**: Must use Gamma WebSocket message format (MessagePack binary)

## Key Decisions

| Decision | Rationale | Outcome |
|----------|-----------|---------|
| Direct Polygon RPC over CLOB API | Article shows 10x latency reduction (500ms → 50ms) for arb windows | — Pending |
| MessagePack for WebSocket | 3x smaller payload, article shows this is critical for speed | ✓ Good |
| Limit orders via CLOB | CLOB API provides off-chain limit order book, cheaper than on-chain market orders | — Pending |
| Go async/parallel | Article shows 15ms → 1ms per update when parallelized | ✓ Good |
| Phase 1: Polymarket only | Complete one venue before adding cross-venue complexity | — Pending |

---
*Last updated: 2026-03-02 after initialization*
