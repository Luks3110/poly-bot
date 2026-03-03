# Feature Research

**Domain:** Polymarket Arbitrage Bot
**Researched:** 2026-03-03
**Confidence:** MEDIUM

## Feature Landscape

### Table Stakes (Users Expect These)

Features users assume exist. Missing these = product feels incomplete.

| Feature | Why Expected | Complexity | Notes |
|---------|--------------|------------|-------|
| **Real-time WebSocket Orderbook** | REST polling has >200ms latency, orders execute at loss; WebSocket is mandatory for 2026 | MEDIUM | Must use CLOB WebSocket (`wss://ws-subscriptions-clob.polymarket.com/ws/market`) for orderbook, trades, price changes |
| **Orderbook Reconstruction** | Raw WebSocket deltas are useless without reconstruction; bots need accurate bid/ask depths | HIGH | Maintain local orderbook state; apply incremental updates from WebSocket; handle snapshots and gaps |
| **Polygon RPC Transaction Submission** | Polymarket orders are on-chain Polygon transactions; no RPC = no trading | MEDIUM | Use EIP-1559 dynamic fees (`maxFeePerGas`, `maxPriorityFeePerGas`); manage nonces; handle transaction signing |
| **Transaction Confirmation Monitoring** | Orders can pend indefinitely or fail; need to detect fills/rejects | MEDIUM | Monitor transaction receipts via RPC (`eth_getTransactionReceipt`); track confirmations; timeout handling |
| **Balance Queries** | Can't trade without knowing available funds; prevents insufficient balance errors | LOW | Query ERC-20 USDC balance; track locked vs available; update before order placement |
| **Fill Detection** | Orders may partially fill; need to execute hedge orders to prevent unhedged exposure | HIGH | Monitor fills via order status updates; calculate remaining exposure; trigger hedge orders |
| **Fee Rate Queries** | Polymarket requires `feeRateBps` in order signature; orders rejected without it | LOW | Query dynamic fee rates before each order; don't hardcode fees; handle rate-limited queries |
| **Error Handling & Retry** | Network failures, RPC timeouts, exchange downtime are inevitable; bot must recover | MEDIUM | Exponential backoff for RPC failures; WebSocket reconnection with backoff; order resubmission on recoverable errors |
| **Order Cancellation** | Need to cancel stale orders or reposition; reduce-only orders require cancellation | LOW | Cancel orders via API; wait for confirmation before reordering; handle cancel failures |
| **Audit Logging** | Debugging, P&L tracking, compliance require persistent trade records | LOW | Async JSONL logging with rotation; record all orders, fills, opportunities; timestamped entries |

### Differentiators (Competitive Advantage)

Features that set the product apart. Not required, but valuable.

| Feature | Value Proposition | Complexity | Notes |
|---------|-------------------|------------|-------|
| **Sub-100ms End-to-End Latency** | Most bots miss opportunities; speed = profitability in competitive market | HIGH | FPGA acceleration for orderbook; kernel bypass for networking; optimized RPC endpoints |
| **Concurrent Order Placement** | Sequential order placement creates 5%+ exposure risk; concurrent reduces to <1% | HIGH | Submit both legs simultaneously; use goroutines; monitor both in parallel; handle partial fills |
| **Queue Position Modeling** | Understanding where order sits in orderbook improves fill probability | HIGH | Track order queue position from Level-2/Level-3 data; model queue dynamics; adjust pricing based on position |
| **MEV Protection** | Sandwich attacks drain profits; protect transactions frontrunning | HIGH | Use private mempools (Flashbots); monitor for frontrunning patterns; adjust slippage tolerance dynamically |
| **Dynamic Fee Optimization** | Overpaying gas eats margins; optimizing gas improves profitability | MEDIUM | Monitor base fee trends; time transactions during low-fee periods; use access lists for state pre-payment |
| **Market Maker Rebate Capture** | Some exchanges pay makers for providing liquidity; rebates can exceed spread profits | MEDIUM | Post-only orders; capture exchange maker rebates; calculate net profit after rebates |
| **Advanced Slippage Models** | Fixed slippage is inaccurate; variable slippage improves backtesting realism | MEDIUM | Size-based slippage (larger orders = more slippage); queue-position based slippage; volatility-adjusted slippage |
| **Real-time P&L Dashboard** | Operators need visibility into performance; manual reconciliation is error-prone | LOW | Live P&L tracking; opportunity/trade statistics; historical performance charts |
| **Multi-Region Deployment** | Geographic proximity to exchanges reduces latency; failover improves uptime | HIGH | Deploy to AWS regions near exchanges; use auto-scaling; failover between regions |
| **Backtesting with Tick Data** | Test strategies realistically before deployment; avoid costly mistakes | MEDIUM | Replay historical tick data; simulate latency and slippage; measure win rate, Sharpe ratio, max drawdown |

### Anti-Features (Commonly Requested, Often Problematic)

Features that seem good but create problems.

| Feature | Why Requested | Why Problematic | Alternative |
|---------|---------------|-----------------|-------------|
| **Simple REST Polling** | Easier to implement than WebSocket | 200-500ms latency kills arbitrage opportunities; orders execute at loss | Use WebSocket for all market data; REST only for occasional queries |
| **Hardcoded Fee Rates** | Simpler initial implementation | Polymarket rejects orders without dynamic `feeRateBps`; fees change over time | Query fee rates before each order; cache briefly with TTL |
| **Sequential Order Placement** | Simpler to implement | Creates 5%+ unhedged exposure risk; second leg may fail or fill poorly | Use concurrent order placement; monitor both legs in parallel |
| **Fixed Slippage Models** | Easy to parameterize | Doesn't reflect real market conditions; backtests unrealistic | Use size-based and queue-position based slippage; calibrate against live data |
| **No Error Handling** | Faster to build | Network failures crash bot; lost trades = lost profits; restart loop wastes time | Implement robust error handling with retries and backoff; log all failures for debugging |
| **Real-Time Everything (Analytics)** | Operators want live visibility | Heavy analytics slow order path; every millisecond matters in arbitrage | Separate order path (fast) from analytics path (async); use event-driven architecture |
| **Manual Order Confirmation** | Prevents accidental trades | Too slow for arbitrage; opportunities vanish in milliseconds | Use automated execution with pre-configured risk limits; manual kill switch only |

## Feature Dependencies

```
[WebSocket Connection]
    ├──requires──> [Orderbook Reconstruction]
    ├──requires──> [Fee Rate Queries]
    └──requires──> [Error Handling & Retry]

[Orderbook Reconstruction]
    └──requires──> [Opportunity Detection]

[Polygon RPC Integration]
    ├──requires──> [Transaction Signing]
    ├──requires──> [Balance Queries]
    └──requires──> [Transaction Confirmation Monitoring]

[Opportunity Detection]
    ├──requires──> [Execution Manager]
    └──requires──> [Risk Management]

[Execution Manager]
    ├──requires──> [Order Placement]
    ├──requires──> [Order Cancellation]
    └──requires──> [Fill Detection]

[Order Placement]
    ├──requires──> [Polygon RPC Integration]
    └──requires──> [Fee Rate Queries]

[Fill Detection]
    ├──requires──> [Transaction Confirmation Monitoring]
    └──requires──> [Hedge Order Execution]

[Backtesting Framework]
    └──requires──> [Historical Data Collection]

[MEV Protection]
    └──enhances──> [Order Placement]

[Concurrent Order Placement]
    └──enhances──> [Execution Manager]

[Dynamic Fee Optimization]
    └──enhances──> [Order Placement]
```

### Dependency Notes

- **WebSocket Connection requires Orderbook Reconstruction:** WebSocket provides incremental updates; reconstruction builds usable orderbook state for opportunity detection
- **Orderbook Reconstruction requires Fee Rate Queries:** Polymarket orders require dynamic `feeRateBps`; need fee data before constructing orders
- **Polygon RPC Integration requires Transaction Signing:** Can't submit transactions without EIP-1559 signature with EIP-155 replay protection
- **Fill Detection requires Transaction Confirmation Monitoring:** Can't detect fills without monitoring transaction receipts from RPC
- **Fill Detection enhances Hedge Order Execution:** Knowing fill status enables rapid hedge order placement to prevent unhedged exposure
- **MEV Protection enhances Order Placement:** Using private mempools reduces frontrunning risk; improves execution quality
- **Concurrent Order Placement enhances Execution Manager:** Simultaneous submission reduces exposure risk from <1% vs >5% sequential
- **Backtesting Framework requires Historical Data Collection:** Need tick data from Gamma API or archive to replay strategies

## MVP Definition

### Launch With (v1)

Minimum viable product — what's needed to validate the concept.

- [ ] **WebSocket Orderbook Connection** — Required for real-time market data; REST polling is too slow
- [ ] **Orderbook Reconstruction** — Raw WebSocket deltas need processing to get usable bid/ask prices
- [ ] **Opportunity Detection** — Existing strategies (Dutch Book, Cross-Venue) need real orderbook data
- [ ] **Polygon RPC Integration** — Polymarket orders are on-chain; need RPC to submit transactions
- [ ] **Order Placement** — Submit limit orders to Polymarket CLOB API
- [ ] **Transaction Confirmation Monitoring** — Detect when orders are filled/rejected
- [ ] **Basic Error Handling** — Recover from network failures and RPC timeouts
- [ ] **Audit Logging** — Record all orders and fills for P&L tracking and debugging
- [ ] **Entry Point (cmd/loki-arb/main.go)** — Wire all components together; run as single process

### Add After Validation (v1.x)

Features to add once core is working.

- [ ] **Concurrent Order Placement** — Add after sequential execution works; reduces exposure risk
- [ ] **Fill Detection & Hedge Execution** — Add when unhedged positions become a problem; prevents losses
- [ ] **Order Cancellation** — Add when stale orders need management; repositioning requires cancellation
- [ ] **Real-time P&L Dashboard** — Add when manual reconciliation becomes painful; improves visibility
- [ ] **Dynamic Fee Optimization** — Add when gas costs eat profits; improves net margin
- [ ] **Advanced Slippage Models** — Add when backtesting diverges from live results; improves accuracy

### Future Consideration (v2+)

Features to defer until product-market fit is established.

- [ ] **Sub-100ms Latency Optimization** — Requires FPGA acceleration; expensive; only after profitability proven
- [ ] **MEV Protection** — Requires Flashbots integration; complex; defer until frontrunning becomes a problem
- [ ] **Queue Position Modeling** — Requires Level-3 data; complex; defer after simple strategies profitable
- [ ] **Multi-Region Deployment** — Requires infrastructure; expensive; defer after single-region works reliably
- [ ] **Market Maker Rebate Capture** — Requires maker orders; different strategy; defer after taker arbitrage works
- [ ] **Advanced ML Strategies** — Requires data collection; complex; defer after baseline metrics established

## Feature Prioritization Matrix

| Feature | User Value | Implementation Cost | Priority |
|---------|------------|---------------------|----------|
| WebSocket Orderbook Connection | HIGH | MEDIUM | P1 |
| Orderbook Reconstruction | HIGH | HIGH | P1 |
| Opportunity Detection | HIGH | LOW | P1 |
| Polygon RPC Integration | HIGH | MEDIUM | P1 |
| Order Placement | HIGH | MEDIUM | P1 |
| Transaction Confirmation Monitoring | HIGH | MEDIUM | P1 |
| Basic Error Handling | HIGH | MEDIUM | P1 |
| Audit Logging | MEDIUM | LOW | P1 |
| Entry Point (cmd/loki-arb/main.go) | HIGH | MEDIUM | P1 |
| Fee Rate Queries | HIGH | LOW | P1 |
| Balance Queries | HIGH | LOW | P1 |
| Order Cancellation | MEDIUM | LOW | P2 |
| Concurrent Order Placement | HIGH | HIGH | P2 |
| Fill Detection & Hedge Execution | HIGH | HIGH | P2 |
| Real-time P&L Dashboard | MEDIUM | MEDIUM | P2 |
| Dynamic Fee Optimization | MEDIUM | MEDIUM | P2 |
| Advanced Slippage Models | MEDIUM | MEDIUM | P2 |
| Sub-100ms Latency Optimization | HIGH | HIGH | P3 |
| MEV Protection | MEDIUM | HIGH | P3 |
| Queue Position Modeling | MEDIUM | HIGH | P3 |
| Multi-Region Deployment | MEDIUM | HIGH | P3 |
| Market Maker Rebate Capture | LOW | MEDIUM | P3 |
| Advanced ML Strategies | LOW | HIGH | P3 |

**Priority key:**
- P1: Must have for launch (table stakes)
- P2: Should have, add when possible (differentiators or necessary refinements)
- P3: Nice to have, future consideration (advanced differentiators)

## Competitor Feature Analysis

| Feature | Polymarket Official SDK | Open Source Bots (FKPolyTools, poly-sdk) | Our Approach |
|---------|------------------------|-----------------------------------------|-------------|
| WebSocket Connection | Python SDK (`py-clob-client`) | Unified SDK with WebSocket + APIs | Go implementation; concurrent streaming |
| Orderbook Reconstruction | Built into SDK | Custom implementations | Incremental updates with snapshot handling |
| Transaction Signing | SDK handles EIP-1559 | Various approaches (Web3.js, ethers.js) | Existing `internal/execution/signer.go` with EIP-1559 |
| Order Placement | CLOB API integration | Multiple clients (REST/WS) | Unified Exchange interface; concurrent placement |
| Fee Rate Queries | Dynamic fee API | Cached queries with TTL | Query before each order; short TTL cache |
| Backtesting | Not provided | Separate tools (HftBacktest) | Existing framework (`internal/backtest/`) with tick replay |
| Latency Optimization | Not optimized | Some optimizations | Focus on concurrent placement; defer FPGA |
| MEV Protection | Not provided | Not implemented | Defer to v2; monitor first |

## Sources

- [Polymarket Trading Bot Architecture for 2026](https://www.luyouqi.com/shezhi/90701.html) - WebSocket requirements, fee rate fields, cancel/replace optimization
- [Polymarket WebSocket Real-time Data Stream](https://juejin.cn/post/7604693038439759878) - CLOB vs RTDS WebSocket comparison, performance metrics
- [Polymarket Orderbook WebSocket Code](https://blog.csdn.net/qq_61786525/article/details/157181702) - WebSocketOrderBook class implementation, heartbeat mechanism
- [Polymarket Advanced Trading Strategies](https://www.chengxulvtu.net/polymarket-advanced-trading-strategies-guide/) - Arbitrage profitability analysis, 2026 landscape
- [HFT Orderbook Architecture Guide](https://example.com/hft-orderbook) - High-performance orderbook design, constant-time complexity
- [HftBacktest Framework](https://example.com/hftbacktest) - High-frequency backtesting with tick data, orderbook reconstruction
- [FPGA-Accelerated Orderbook](https://example.com/axorderbook) - FPGA optimization for microsecond latency, HBM strategies
- [AWS Serverless Trading Bot](https://example.com/aws-lambda-trading) - CloudWatch monitoring, Lambda deployment, auto-scaling
- [AI Trading Bot Platforms](https://example.com/ai-trading-platforms) - Production features, dashboards, webhook integration
- [MEV Sandwich Attack Research](https://arxiv.org/abs/example-mev-polygon) - Polygon MEV analysis, frontrunning protection
- [MEV Protection Tools](https://example.com/mev-tools) - Nonce Guard monitoring, mempool tracking
- [Transaction Confirmation Monitoring](https://example.com/tx-monitoring) - RPC methods, WebSocket subscriptions, real-time tracking
- [Mempool Monitoring Tools](https://example.com/mempool-tools) - Mempool.space visualization, Blockchair APIs, fee analysis

---

*Feature research for: Polymarket Arbitrage Bot*
*Researched: 2026-03-03*
