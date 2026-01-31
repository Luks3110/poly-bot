# Loki-Arb Engine Design

**Date:** 2025-01-30
**Status:** Approved

## Overview

High-performance arbitrage engine for prediction markets. Exploits price discrepancies between Polymarket (on-chain) and Kalshi (centralized).

## Decisions

| Decision | Choice |
|----------|--------|
| Exchanges | Polymarket + Kalshi |
| Strategies | Dutch Book Scanner + Cross-Venue Spreader (parallel) |
| Key management | Environment variable (`POLY_PRIVATE_KEY`) |
| Event mapping | Curated watchlist (explicit market pairs) |
| Spread threshold | 3.5% fixed |
| Risk limits | Per-market ($1k) + Global ($10k) |
| Execution order | Polymarket first (confirm uncertain leg) |
| Audit logging | Async JSONL with batch fsync (100ms/100 records) |
| Circuit breaker | Latency (>200ms) + 3 consecutive failures + $500 drawdown |

## Project Structure

```
poly-bot/
├── cmd/
│   └── loki-arb/
│       └── main.go              # Entry point
├── internal/
│   ├── exchange/
│   │   ├── polymarket/          # Gamma WebSocket + on-chain execution
│   │   └── kalshi/              # REST/WebSocket client
│   ├── strategy/
│   │   ├── dutchbook.go         # Dutch Book Scanner
│   │   └── crossvenue.go        # Cross-Venue Spreader
│   ├── execution/
│   │   ├── manager.go           # Execution coordinator
│   │   └── signer.go            # EVM transaction signing
│   ├── risk/
│   │   ├── limits.go            # Position limits
│   │   └── circuit.go           # Circuit breaker
│   └── audit/
│       └── logger.go            # Async audit trail
├── config/
│   ├── config.yaml              # Runtime configuration
│   └── watchlist.yaml           # Market pairs to monitor
└── docs/
    └── plans/
```

## Core Types

```go
type MarketTick struct {
    EventID   string
    Outcome   string    // "YES" or "NO"
    BidPrice  float64
    AskPrice  float64
    BidSize   float64
    AskSize   float64
    Exchange  string    // "polymarket" or "kalshi"
    Timestamp time.Time
}

type MarketPair struct {
    PolymarketID string
    KalshiTicker string
    Label        string
}

type Opportunity struct {
    Type       string      // "dutch_book" or "cross_venue"
    Pair       *MarketPair
    BuyVenue   string
    BuyPrice   float64
    SellVenue  string
    SellPrice  float64
    Spread     float64
    MaxSize    float64
    DetectedAt time.Time
}

type Execution struct {
    OpportunityID string
    Orders        []OrderResult
    NetPnL        float64
    Status        string  // "success", "partial", "failed"
    Timestamp     time.Time
}
```

## Concurrency Model

```
┌─────────────────┐     ┌─────────────────┐
│  Polymarket WS  │     │   Kalshi WS     │
└────────┬────────┘     └────────┬────────┘
         │                       │
         └───────────┬───────────┘
                     ▼
            tickChan (buffered 1000)
                     │
         ┌───────────┴───────────┐
         ▼                       ▼
┌─────────────────┐     ┌─────────────────┐
│  Dutch Book     │     │  Cross-Venue    │
│  Scanner        │     │  Spreader       │
└────────┬────────┘     └────────┬────────┘
         │                       │
         └───────────┬───────────┘
                     ▼
            oppChan (buffered 100)
                     │
                     ▼
         ┌───────────────────────┐
         │   Execution Manager   │◄── Risk Limits + Circuit Breaker
         └───────────┬───────────┘
                     │
                     ▼
            auditChan (buffered 10000)
                     │
                     ▼
         ┌───────────────────────┐
         │  Audit Writer (async) │
         └───────────────────────┘
```

## Execution Flow

1. **Pre-flight checks:** Spread still >3.5%, within limits, circuit breaker healthy
2. **Size calculation:** min(opportunity size, market limit, global limit)
3. **Leg 1 - Polymarket:** Sign tx, submit to Polygon, wait for confirmation (30s timeout)
4. **Leg 2 - Kalshi:** Place REST order, wait for fill (5s timeout)
5. **Record:** Write execution to audit channel

If Polymarket succeeds but Kalshi fails: log as "partial" with `UNHEDGED_POSITION` flag. Requires manual attention.

## Circuit Breaker

| Condition | Threshold | Action |
|-----------|-----------|--------|
| Latency spike | >200ms (10s rolling) | Halt |
| Execution failures | 3 consecutive | Halt |
| P&L drawdown | >$500 session loss | Halt |

Recovery requires manual restart after log investigation.

## Configuration

**Environment variables:**
- `POLY_PRIVATE_KEY` - Polygon wallet private key
- `POLY_RPC_URL` - Alchemy/Infura endpoint
- `KALSHI_API_KEY` - Kalshi API key
- `KALSHI_API_SECRET` - Kalshi API secret

**config/config.yaml:**
```yaml
risk:
  max_position_per_market: 1000.0
  max_global_exposure: 10000.0
  min_spread_pct: 3.5
  session_loss_limit: 500.0

circuit_breaker:
  max_latency_ms: 200
  max_consecutive_failures: 3

execution:
  poly_confirm_timeout: 30s
  kalshi_confirm_timeout: 5s

audit:
  dir: ./audit
  flush_interval: 100ms
  flush_count: 100
```

**config/watchlist.yaml:**
```yaml
pairs:
  - label: "Trump wins 2024"
    polymarket_id: "0x1234..."
    kalshi_ticker: "PRES-2024-TRUMP"
```

## Audit Trail

Format: Newline-delimited JSON, daily files (`./audit/2025-01-30.jsonl`)

Record types: `tick`, `opportunity`, `execution`, `circuit_break`

Implementation: Async channel (buffered 10k) → background writer with fsync every 100ms or 100 records.
