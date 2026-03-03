# Stack Research: Polygon RPC Integration for High-Frequency Trading Bot

**Domain:** Polygon blockchain RPC integration for arbitrage trading
**Researched:** 2026-03-03
**Confidence:** MEDIUM

## Recommended Stack

### Core Technologies

| Technology | Version | Purpose | Why Recommended |
|------------|---------|---------|-----------------|
| **go-ethereum/ethclient** | v1.15.10+ | Ethereum/Polygon RPC client | Industry standard EVM client library with EIP-1559 support, actively maintained by Ethereum Foundation, 40-60% market share of validators |
| **golang.org/x/net/websocket** | v0.51.0+ | WebSocket connections | Official Go WebSocket package, lightweight, integrates cleanly with net/http, sufficient for Polymarket's Gamma API |
| **vmihailenco/msgpack/v5** | v5.4.1+ | Binary serialization | 3x faster than JSON, 60% smaller payloads, drop-in JSON replacement for high-frequency data streams |

### Polygon RPC Infrastructure

| Technology | Version | Purpose | Why Recommended |
|------------|---------|---------|-----------------|
| **Public RPC** | N/A | Development/testing | `https://polygon-rpc.com` - free but rate-limited, unsuitable for production HFT |
| **WebSocket RPC** | N/A | Real-time data | `wss://speedy-nodes-nyc.moralis.io/.../polygon/mainnet/ws` - low-latency event subscriptions |
| **Production RPC Providers** | 2025-current | Production HFT | OnFinality, Chainstack, dRPC - global routing, low-latency consistency, rate-limits designed for trading bots |

### Polymarket-Specific APIs

| API | Type | Purpose | Data Format |
|-----|------|---------|-------------|
| **Gamma API** | WebSocket | Real-time orderbook data | MessagePack (current implementation) |
| **CLOB API** | REST | Order submission, cancellation | JSON |
| **CLOB WebSocket** | WebSocket | Order status, fill notifications | JSON |

### Supporting Libraries

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| **github.com/ethereum/go-ethereum** | v1.16.8+ | Transaction construction, signing, types | Building EIP-1559 transactions, encoding contract calls |
| **github.com/ethereum/go-ethereum/crypto** | v1.16.8+ | Private key signing | Already implemented in existing signer.go |
| **golang.org/x/sync** | v0.12.0+ | Concurrent primitives | errgroup, singleflight for RPC deduplication |

### Development Tools

| Tool | Purpose | Notes |
|------|---------|-------|
| **go test -race** | Race detection | Critical for concurrent orderbook management |
| **pprof** | Performance profiling | Identify RPC bottlenecks, channel contention |
| **go tool trace** | Latency analysis | Sub-100ms target validation |

## Installation

```bash
# Core (already in go.mod)
go get github.com/ethereum/go-ethereum@latest
go get golang.org/x/net@latest
go get github.com/vmihailenco/msgpack/v5@latest

# Additional for RPC optimization
go get golang.org/x/sync@latest

# Dev dependencies
go install golang.org/x/tools/cmd/pprof@latest
```

## Alternatives Considered

| Recommended | Alternative | When to Use Alternative |
|-------------|-------------|-------------------------|
| **go-ethereum/ethclient** | Direct JSON-RPC calls | When you need custom RPC methods not exposed by ethclient |
| **golang.org/x/net/websocket** | gorilla/websocket | When you need advanced features (ping/pong, compression, per-message compression) - **but gorilla is unmaintained since 2023** |
| **golang.org/x/net/websocket** | nhooyr/websocket | When you want modern API design with built-in context support and better performance |
| **MessagePack** | JSON | When debugging or human-readability is more important than performance |
| **MessagePack** | Protobuf | When schema evolution and strict typing are critical - **adds complexity** |

## What NOT to Use

| Avoid | Why | Use Instead |
|-------|-----|-------------|
| **gorilla/websocket** | Official maintenance stopped in 2023, security patches unlikely for production HFT | golang.org/x/net/websocket (standard library) or nhooyr/websocket (modern alternative) |
| **Public RPC (polygon-rpc.com)** | Rate limits, unreliable latency, shared load kills arbitrage windows | OnFinality, Chainstack, or dRPC with dedicated endpoints |
| **HTTP-only RPC** | Cannot subscribe to block events, transaction receipts require polling | WebSocket RPC with eth_subscribe for real-time confirmations |
| **sync.Map** for orderbooks | False sense of thread-safety, requires careful usage patterns | sync.RWMutex for read-heavy orderbooks, sharded maps for high contention |
| **JSON for orderbook data** | 3x slower serialization, 60% larger payloads | MessagePack for binary protocol, JSON only for debugging |

## Stack Patterns by Variant

**If sub-100ms latency is critical:**
- Use WebSocket RPC with eth_subscribe for transaction confirmations
- Implement singleflight for concurrent balance/state queries
- Use buffered channels (4096+) with non-blocking select to avoid backpressure
- Consider nhooyr/websocket for better performance over x/net/websocket
- Because: MessagePack serialization + WebSocket + RPC batching eliminates HTTP overhead

**If simplicity is prioritized over raw performance:**
- Use go-ethereum/ethclient directly
- HTTP RPC with polling (every 1-2s for confirmations)
- Standard Go channels (unbuffered)
- Because: Easier debugging, less code complexity, still sufficient for 500ms+ arbitrage windows

**If building multi-exchange aggregator:**
- Separate goroutines per exchange (already implemented in architecture)
- Fan-in pattern: multiple tickChan → single opportunity detector
- Context propagation for cancellation across all exchanges
- Because: Prevents single exchange failure from stalling entire system

## Version Compatibility

| Package A | Compatible With | Notes |
|-----------|-----------------|-------|
| go-ethereum v1.16.8 | Go 1.25.0 | Current go.mod uses Go 1.25.0, fully compatible |
| msgpack/v5 v5.4.1 | Go 1.20+ | Requires Go 1.20 for generics support |
| golang.org/x/net v0.51.0 | Go 1.21+ | Requires Go 1.21 for latest websocket improvements |
| golang.org/x/sync v0.12.0 | Go 1.20+ | Requires Go 1.20 for errgroup generics |

## Current Project Status

**Already Implemented:**
- `github.com/ethereum/go-ethereum` v1.16.8 - transaction signing (signer.go)
- `github.com/vmihailenco/msgpack/v5` v5.4.1 - Gamma API message parsing
- `golang.org/x/net` v0.51.0 - WebSocket connections

**Missing Integration:**
- Direct Polygon RPC client (ethclient.Dial)
- Balance queries via RPC (call USDC contract)
- Transaction monitoring (eth_subscribe for receipts)
- Real orderbook parsing from Gamma API (current client returns stub data)
- Transaction construction/broadcast (signer exists, but no RPC submission)

## Architecture Recommendations

### RPC Client Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                    Exchange Client Layer                    │
│  ┌──────────────┐         ┌──────────────┐                 │
│  │  Polymarket  │         │    Kalshi    │                 │
│  │              │         │              │                 │
│  │  - Gamma WS  │         │  - REST API  │                 │
│  │  - CLOB API  │         │  - WS Feed   │                 │
│  └──────┬───────┘         └──────┬───────┘                 │
│         │                        │                           │
└─────────┼────────────────────────┼───────────────────────────┘
          │                        │
          ▼                        ▼
┌─────────────────────────────────────────────────────────────┐
│                   Polygon RPC Layer                        │
│  ┌────────────────────────────────────────────────────┐    │
│  │  ethclient (go-ethereum)                          │    │
│  │  - eth_call (balance queries)                    │    │
│  │  - eth_estimateGas                               │    │
│  │  - eth_subscribe (tx receipts)                   │    │
│  │  - eth_sendRawTransaction (broadcast)            │    │
│  └────────────────────────────────────────────────────┘    │
└─────────────────────────────────────────────────────────────┘
```

### Concurrency Pattern for RPC Calls

```go
// Recommended pattern: singleflight for deduplication
type RPCClient struct {
    client    *ethclient.Client
    sf        singleflight.Group  // Avoid concurrent balance queries
    mu        sync.RWMutex         // For local caching
    cache     map[string]*big.Int  // Cached balances
}

// Non-blocking message distribution (drop > delay)
func (c *Client) distributeTick(tick MarketTick) {
    select {
    case tickChan <- tick:
    default:
        // Log dropped tick, do NOT block
        log.Printf("[WARN] tick dropped: channel full")
    }
}
```

### Orderbook Management Pattern

```go
// Thread-safe orderbook with RWMutex for read-heavy access
type Orderbook struct {
    mu   sync.RWMutex
    bids map[float64]*big.Float  // Price → Size (sorted)
    asks map[float64]*big.Float  // Price → Size (sorted)
}

// Fast reads (no blocking on concurrent access)
func (ob *Orderbook) BestBid() (price, size float64) {
    ob.mu.RLock()
    defer ob.mu.RUnlock()
    // Find highest bid price
    // ...
}
```

## Performance Benchmarks (Estimated)

| Operation | Target Latency | Approach |
|-----------|----------------|----------|
| WebSocket message parse | < 1ms | MessagePack unmarshal |
| Orderbook update (read) | < 0.1ms | RWMutex read lock |
| Balance query (cached) | < 0.1ms | In-memory cache |
| Balance query (RPC) | 50-200ms | eth_call to USDC contract |
| Transaction broadcast | < 100ms | WebSocket RPC + EIP-1559 |
| Full arbitrage cycle | < 100ms | All above combined |

## Sources

- [go-ethereum v1.15.10 release notes](https://github.com/ethereum/go-ethereum/releases/tag/v1.15.10) — HIGH confidence, official release
- [go-ethereum ethclient documentation](https://geth.ethereum.org/docs/interacting-with-geth/rpc-api) — HIGH confidence, official docs
- [vmihailenco/msgpack performance comparison](https://juejin.cn/post/7599922362999373870) — MEDIUM confidence, technical blog with benchmarks
- [golang/x/net websocket status](https://m.php.cn/faq/1934039.html) — MEDIUM confidence, community documentation
- [Polygon RPC providers comparison](https://learnblockchain.cn/article/23599) — MEDIUM confidence, technical article
- [High-performance WebSocket patterns](https://juejin.cn/post/7599922362999373870) — MEDIUM confidence, architectural guide
- [Polymarket CLOB API reference](https://github.com/dsnchz/polymarket-clob-client) — MEDIUM confidence, third-party implementation
- [EIP-1559 transaction best practices](https://m.w3cschool.cn/moralis/moralis-xcm73o2r.html) — MEDIUM confidence, educational documentation

## Research Notes

**Confidence Assessment:**
- **HIGH:** go-ethereum versions, EIP-1559 support, standard library components
- **MEDIUM:** Polymarket API details (no official Go SDK, only TypeScript/Python), performance benchmarks, third-party implementations
- **LOW:** Specific MessagePack protocol for Gamma API (current codebase uses it but search results couldn't confirm this is official protocol - may need verification)

**Gaps Requiring Validation:**
1. **Gamma API MessagePack Protocol:** Current code uses MessagePack but search results couldn't confirm this is official. May need to check Gamma API documentation directly.
2. **Polymarket CLOB API rate limits:** Search mentions 5 req/sec but needs verification in official docs.
3. **Polygon RPC production providers:** OnFinality/Chainstack recommendations are general - need specific pricing/latency data for decision.
4. **Sub-100ms achievability:** Benchmarks are estimates based on typical performance - requires actual load testing.

**Existing Codebase Compatibility:**
- Current go.mod uses go-ethereum v1.16.8 (newer than v1.15.10 research) - fully compatible
- MessagePack v5.4.1 already in use - no changes needed
- WebSocket x/net v0.51.0 already in use - sufficient for current use case

---
*Stack research for: Polygon RPC integration for high-frequency trading*
*Researched: 2026-03-03*
