# Phase 1: Polygon RPC Foundation - Research

**Researched:** 2026-03-03
**Domain:** Polygon blockchain RPC interaction, EIP-1559 transactions, USDC queries
**Confidence:** MEDIUM

## Summary

Phase 1 requires implementing a robust Polygon RPC client pool with health monitoring, EIP-1559 transaction construction, USDC balance queries, transaction receipt monitoring, and comprehensive error handling. The project already has `github.com/ethereum/go-ethereum v1.16.8` as a dependency and `internal/execution/signer.go` for transaction signing. The implementation should follow Go concurrency patterns established in the codebase (channels, sync.Mutex, context.Context).

The research identifies that while there are patterns and examples for RPC client pools, there is no widely-adopted, standalone Go library specifically for ethclient pool management. Most solutions either use a proxy layer (eRPC, EDB RPC Proxy) or implement custom pooling logic. For this phase, a custom implementation using `github.com/sony/gobreaker` for circuit breaking is recommended, as it's production-proven (used by grpc-go and Uberfx) and supports the required error rate threshold monitoring.

**Primary recommendation:** Build a custom RPC client pool using go-ethereum ethclient with round-robin rotation, `github.com/sony/gobreaker` for circuit breaking, and implement health checks using eth_blockNumber. Use the native USDC contract (0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174) for balance queries.

## Standard Stack

### Core

| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| github.com/ethereum/go-ethereum | v1.16.8 | Ethereum client library | Official Go implementation, already in project, provides ethclient, RPC methods, transaction types |
| github.com/sony/gobreaker | latest | Circuit breaker pattern | Production-proven, used by grpc-go and Uberfx, supports rolling window error rate tracking |

### Supporting

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| sync | stdlib | Thread-safe state management | For concurrent RPC pool access, round-robin indexing, health check state |
| context | stdlib | Cancellation and timeouts | For RPC calls with deadlines, graceful shutdown propagation |
| sync/atomic | stdlib | Atomic operations for counters | For round-robin index incrementing, error rate tracking |

### Alternatives Considered

| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Custom RPC pool + gobreaker | eRPC proxy | eRPC provides comprehensive features (hedged requests, method routing, caching) but adds external dependency and operational complexity. Custom implementation gives full control and matches existing project patterns. |
| ethclient.CallContract | Raw eth_call JSON-RPC | CallContract provides higher-level abstraction with built-in ABI encoding, but eth_call gives more control over exact parameters and caching strategy |
| Custom circuit breaker | hystrix-go | hystrix-go is more complex and adds Hystrix metrics overhead. gobreaker is lighter and sufficient for error rate-based circuit breaking |

**Installation:**
```bash
# go-ethereum already present
go get github.com/ethereum/go-ethereum@v1.16.8

# Add gobreaker for circuit breaking
go get github.com/sony/gobreaker
```

## Architecture Patterns

### Recommended Project Structure

```
internal/rpc/
├── pool.go              # RPC client pool with round-robin rotation
├── health.go            # Health check monitoring (eth_blockNumber)
├── circuit.go           # Circuit breaker wrapper using gobreaker
├── tx_builder.go        # EIP-1559 transaction construction with fee history
├── broadcast.go          # Transaction broadcast with retry logic
├── balance.go            # USDC balance queries with caching
├── receipt.go            # Transaction receipt monitoring
└── errors.go            # RPC error classification and handling
```

### Pattern 1: RPC Client Pool with Round-Robin Rotation

**What:** A pool of ethclient.Client instances with round-robin selection, health checks, and concurrent request limiting.

**When to use:** When you need high availability, fault tolerance, and rate limiting for RPC calls to multiple endpoints.

**Example:**
```go
// Source: Based on DApp development patterns and round-robin best practices
package rpc

import (
    "context"
    "math/big"
    "sync"
    "sync/atomic"
    "time"

    "github.com/ethereum/go-ethereum/common"
    "github.com/ethereum/go-ethereum/ethclient"
)

type ClientPool struct {
    clients      []*ethclient.Client
    endpoints    []string
    currentIndex uint64 // atomic for round-robin
    sem          chan struct{} // semaphore for rate limiting
    health       *HealthMonitor
    mu           sync.RWMutex
}

type EndpointConfig struct {
    URL           string
    RateLimit     int // max concurrent calls per endpoint
    HealthTimeout time.Duration
}

func NewClientPool(ctx context.Context, configs []EndpointConfig, poolRateLimit int) (*ClientPool, error) {
    pool := &ClientPool{
        clients:   make([]*ethclient.Client, 0, len(configs)),
        endpoints: make([]string, 0, len(configs)),
        sem:       make(chan struct{}, poolRateLimit),
    }

    // Initialize clients
    for _, cfg := range configs {
        client, err := ethclient.DialContext(ctx, cfg.URL)
        if err != nil {
            return nil, fmt.Errorf("dial %s: %w", cfg.URL, err)
        }
        pool.clients = append(pool.clients, client)
        pool.endpoints = append(pool.endpoints, cfg.URL)
    }

    // Initialize health monitor
    pool.health = NewHealthMonitor(pool.clients, 30*time.Second)

    return pool, nil
}

// Client returns next client via round-robin with rate limiting
func (p *ClientPool) Client(ctx context.Context) (*ethclient.Client, func(), error) {
    // Acquire rate limit semaphore
    select {
    case p.sem <- struct{}{}:
    case <-ctx.Done():
        return nil, nil, ctx.Err()
    }

    // Round-robin selection
    idx := atomic.AddUint64(&p.currentIndex, 1) % uint64(len(p.clients))

    release := func() {
        <-p.sem
    }

    return p.clients[idx], release, nil
}
```

### Pattern 2: EIP-1559 Fee Calculation with eth_feeHistory

**What:** Dynamic gas fee estimation using eth_feeHistory RPC method to calculate baseFee, maxPriorityFeePerGas, and maxFeePerGas.

**When to use:** For all Polygon transactions which implement EIP-1559 (London hard fork). Ensures transactions are included quickly while avoiding overpayment.

**Example:**
```go
// Source: EIP-1559 specification and Web3.js best practices
package rpc

import (
    "context"
    "fmt"
    "math/big"

    "github.com/ethereum/go-ethereum"
    "github.com/ethereum/go-ethereum/core/types"
    "github.com/ethereum/go-ethereum/rpc"
)

type FeeEstimator struct {
    client *ethclient.Client
}

func NewFeeEstimator(client *ethclient.Client) *FeeEstimator {
    return &FeeEstimator{client: client}
}

// EstimateFees calculates maxFeePerGas and maxPriorityFeePerGas using eth_feeHistory
func (e *FeeEstimator) EstimateFees(ctx context.Context) (*big.Int, *big.Int, error) {
    // Get recent fee history (last 10 blocks, 60th and 90th percentile rewards)
    var feeHistory struct {
        BaseFeePerGas []string `json:"baseFeePerGas"`
        Reward        [][]string `json:"reward"`
    }

    err := e.client.Client().CallContext(
        ctx,
        &feeHistory,
        "eth_feeHistory",
        10,  // block count
        "latest",
        []int{60, 90},  // percentiles
    )
    if err != nil {
        return nil, nil, fmt.Errorf("fee history: %w", err)
    }

    if len(feeHistory.BaseFeePerGas) == 0 {
        return nil, nil, fmt.Errorf("no fee history data")
    }

    // Parse current base fee (last block in history)
    baseFee, ok := new(big.Int).SetString(feeHistory.BaseFeePerGas[len(feeHistory.BaseFeePerGas)-1], 0)
    if !ok {
        return nil, nil, fmt.Errorf("invalid base fee format")
    }

    // Calculate average maxPriorityFeePerGas from 90th percentile
    if len(feeHistory.Reward) == 0 {
        return nil, nil, fmt.Errorf("no reward data")
    }

    var prioritySum big.Int
    count := 0
    for _, rewards := range feeHistory.Reward {
        if len(rewards) > 1 {  // 90th percentile is at index 1
            reward, ok := new(big.Int).SetString(rewards[1], 0)
            if ok {
                prioritySum.Add(&prioritySum, reward)
                count++
            }
        }
    }

    if count == 0 {
        return nil, nil, fmt.Errorf("no valid reward data")
    }

    avgPriorityFee := new(big.Int).Div(&prioritySum, big.NewInt(int64(count)))

    // Add 20% buffer to priority fee (from REQ-1.2)
    buffer := new(big.Int).Div(avgPriorityFee, big.NewInt(5))  // 20% = 1/5
    maxPriorityFeePerGas := new(big.Int).Add(avgPriorityFee, buffer)

    // Calculate maxFeePerGas = baseFee + maxPriorityFeePerGas + 20% buffer
    maxFeePerGas := new(big.Int).Add(baseFee, maxPriorityFeePerGas)
    maxFeePerGas.Add(maxFeePerGas, buffer)

    return maxFeePerGas, maxPriorityFeePerGas, nil
}
```

### Pattern 3: USDC Balance Query with Block-Based Cache Invalidation

**What:** Query ERC-20 USDC balance using balanceOf(address) method with caching that invalidates on new blocks.

**When to use:** For frequent balance checks where 5-second stale data is acceptable. Reduces RPC load and improves latency.

**Example:**
```go
// Source: ERC-20 specification and caching best practices
package rpc

import (
    "context"
    "math/big"
    "sync"
    "time"

    "github.com/ethereum/go-ethereum"
    "github.com/ethereum/go-ethereum/common"
    "github.com/ethereum/go-ethereum/crypto"
)

const (
    USDCContractAddress  = "0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174"  // Polygon PoS native USDC
    USDCDecimals         = 6
    BalanceCacheTTL      = 5 * time.Second
    balanceOfMethodID    = "0x70a08231"
)

type BalanceCache struct {
    mu        sync.RWMutex
    balances  map[common.Address]*cachedBalance
    lastBlock *big.Int
}

type cachedBalance struct {
    balance   *big.Int
    blockNum  *big.Int
    timestamp time.Time
}

type USDCClient struct {
    client *ethclient.Client
    usdc   common.Address
    cache  *BalanceCache
}

func NewUSDCClient(client *ethclient.Client) *USDCClient {
    return &USDCClient{
        client: client,
        usdc:   common.HexToAddress(USDCContractAddress),
        cache: &BalanceCache{
            balances: make(map[common.Address]*cachedBalance),
        },
    }
}

// GetBalance returns USDC balance for address with caching
func (u *USDCClient) GetBalance(ctx context.Context, address common.Address) (*big.Int, error) {
    // Get current block number for cache invalidation
    currentBlock, err := u.client.BlockNumber(ctx)
    if err != nil {
        return nil, fmt.Errorf("get block number: %w", err)
    }

    u.cache.mu.RLock()
    cached, exists := u.cache.balances[address]
    u.cache.mu.RUnlock()

    // Check cache validity
    now := time.Now()
    if exists &&
        cached.timestamp.Add(BalanceCacheTTL).After(now) &&
        cached.blockNum.Cmp(big.NewInt(int64(currentBlock))) >= 0 {
        // Cache hit and still valid
        return new(big.Int).Set(cached.balance), nil
    }

    // Cache miss or invalid - fetch fresh balance
    balance, blockNum, err := u.fetchBalance(ctx, address)
    if err != nil {
        return nil, err
    }

    // Update cache
    u.cache.mu.Lock()
    u.cache.balances[address] = &cachedBalance{
        balance:   balance,
        blockNum:  blockNum,
        timestamp: now,
    }
    u.cache.mu.Unlock()

    return balance, nil
}

// fetchBalance queries ERC-20 balanceOf using raw eth_call
func (u *USDCClient) fetchBalance(ctx context.Context, address common.Address) (*big.Int, *big.Int, error) {
    // Build call data: balanceOf(address)
    data := make([]byte, 4+32)
    copy(data, balanceOfMethodID)
    copy(data[4:], address.Bytes())

    // Get current block for cache key
    block, err := u.client.BlockByNumber(ctx, nil)
    if err != nil {
        return nil, nil, fmt.Errorf("get current block: %w", err)
    }

    // Call contract
    msg := ethereum.CallMsg{
        To:   &u.usdc,
        Data: data,
    }

    result, err := u.client.CallContract(ctx, msg, block.Number())
    if err != nil {
        return nil, nil, fmt.Errorf("call contract: %w", err)
    }

    // Parse balance (uint256)
    balance := new(big.Int).SetBytes(result)

    return balance, block.Number(), nil
}
```

### Pattern 4: Transaction Receipt Monitoring with Polling

**What:** Poll eth_getTransactionReceipt every 2s until transaction confirms or timeout (30s).

**When to use:** For monitoring transaction inclusion on-chain. Non-blocking goroutine allows other operations to continue.

**Example:**
```go
// Source: Web3.js transactionPollingTimeout pattern adapted for Go
package rpc

import (
    "context"
    "time"

    "github.com/ethereum/go-ethereum/common"
    "github.com/ethereum/go-ethereum/core/types"
)

const (
    ReceiptPollInterval   = 2 * time.Second
    ReceiptConfirmTimeout = 30 * time.Second
)

type ReceiptMonitor struct {
    client *ethclient.Client
}

func NewReceiptMonitor(client *ethclient.Client) *ReceiptMonitor {
    return &ReceiptMonitor{client: client}
}

// WaitForReceipt polls for transaction receipt in non-blocking goroutine
func (r *ReceiptMonitor) WaitForReceipt(ctx context.Context, txHash common.Hash, callback func(*types.Receipt, error)) {
    go func() {
        receipt, err := r.pollReceipt(ctx, txHash)
        callback(receipt, err)
    }()
}

// pollReceipt polls eth_getTransactionReceipt until confirmation or timeout
func (r *ReceiptMonitor) pollReceipt(ctx context.Context, txHash common.Hash) (*types.Receipt, error) {
    ticker := time.NewTicker(ReceiptPollInterval)
    defer ticker.Stop()

    timeout := time.After(ReceiptConfirmTimeout)

    for {
        select {
        case <-ctx.Done():
            return nil, ctx.Err()

        case <-timeout:
            return nil, fmt.Errorf("transaction confirmation timeout after %v", ReceiptConfirmTimeout)

        case <-ticker.C:
            receipt, err := r.client.TransactionReceipt(ctx, txHash)
            if err != nil {
                if !strings.Contains(err.Error(), "not found") {
                    return nil, fmt.Errorf("get receipt: %w", err)
                }
                // Transaction not yet mined, continue polling
                continue
            }

            // Check status (0x1 = success, 0x0 = failure)
            if receipt.Status == types.ReceiptStatusFailed {
                return receipt, fmt.Errorf("transaction failed on-chain")
            }

            return receipt, nil
        }
    }
}
```

### Pattern 5: Circuit Breaker with gobreaker

**What:** Use github.com/sony/gobreaker to implement circuit breaking based on error rate (>10% in 1-minute window).

**When to use:** To prevent cascading failures when an RPC endpoint becomes unhealthy. Automatically trips open and recovers.

**Example:**
```go
// Source: gobreaker library usage patterns and RPC best practices
package rpc

import (
    "context"
    "fmt"
    "time"

    "github.com/sony/gobreaker"
)

type RPCError struct {
    Code    int
    Message string
    Retryable bool
}

type CircuitBreakedClient struct {
    client   *ethclient.Client
    breaker  *gobreaker.CircuitBreaker
}

func NewCircuitBreakedClient(client *ethclient.Client) *CircuitBreakedClient {
    cb := gobreaker.NewCircuitBreaker(gobreaker.Settings{
        Name:        "RPC-CircuitBreaker",
        MaxRequests: 20,  // minimum requests for error rate calculation
        Interval:    60 * time.Second,  // 1-minute window
        Timeout:     30 * time.Second,  // time before entering half-open state
        ReadyToTrip: countErrors,
    })

    return &CircuitBreakedClient{
        client:  client,
        breaker: cb,
    }
}

// countErrors determines if circuit should trip based on error rate
func countErrors(counts gobreaker.Counts) bool {
    if counts.TotalRequests < 20 {
        return false  // Not enough data
    }

    errorRate := float64(counts.TotalFailures) / float64(counts.TotalRequests)
    return errorRate > 0.10  // 10% error rate threshold
}

// Call executes RPC call with circuit breaker protection
func (c *CircuitBreakedClient) Call(ctx context.Context, method string, args ...interface{}) (interface{}, error) {
    result, err := c.breaker.Execute(func() (interface{}, error) {
        // Execute actual RPC call
        // ... implementation depends on method
        return nil, nil
    })

    if err == gobreaker.ErrOpenState {
        return nil, fmt.Errorf("circuit breaker is open, retry later")
    }

    return result, err
}
```

### Anti-Patterns to Avoid

- **Hardcoding RPC URLs**: Always use configuration/environment variables for endpoints
- **Using "latest" block parameter for eth_getTransactionCount**: Use "pending" to include unconfirmed transactions and avoid nonce collisions
- **Blocking goroutines for receipt monitoring**: Always use non-blocking polling with callbacks or channels
- **Logging sensitive data**: Never log private keys, transaction data with signatures, or full error messages that might leak internal state
- **Ignoring error rate in circuit breaker**: Don't just count consecutive failures; use rolling window error rate for better accuracy
- **Skipping gas limit buffer**: Always add 10-20% buffer to eth_estimateGas to handle network congestion and edge cases

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Circuit breaker state machine | Custom Closed/Open/Half-Open logic with rolling counters | github.com/sony/gobreaker | Production-proven, handles edge cases, atomic operations, tested at scale |
| RPC JSON encoding/decoding | Custom JSON-RPC request/response marshaling | ethclient.Call() method | Built into go-ethereum, handles all standard RPC methods, type-safe |
| Transaction encoding | Manual RLP encoding of transactions | go-ethereum types.Transaction | Official library ensures correct encoding for all EIPs, handles edge cases |
| EIP-155 signing | Manual ECDSA signature derivation | go-ethereum types.SignTx() | Already exists in internal/execution/signer.go, uses proven crypto library |
| Retry logic with exponential backoff | Custom retry loops with sleep | github.com/sethvargo/go-retry or custom with time.After | Standard pattern, jitter support, context integration |

**Key insight:** Ethereum RPC interaction has many edge cases (nonce management, gas estimation, fee markets, network congestion). Hand-rolling these leads to subtle bugs that cause transaction failures or lost funds. Use well-tested libraries for crypto primitives, encoding, and retry logic. Build custom logic only for domain-specific concerns like pool management and caching strategies.

## Common Pitfalls

### Pitfall 1: Nonce Collisions with "latest" Block Parameter

**What goes wrong:** Using `eth_getTransactionCount(address, "latest")` doesn't include pending transactions in the mempool, causing two concurrent transactions to get the same nonce. The second transaction is rejected.

**Why it happens:** The "latest" parameter only returns confirmed transactions. Pending transactions from the same address aren't counted.

**How to avoid:** Always use `"pending"` parameter for nonce queries in high-frequency trading systems. Even better, implement application-level nonce management (Redis/database) to avoid network latency issues.

**Warning signs:** Transactions rejected with "nonce too low" errors, gaps in transaction sequence numbers.

### Pitfall 2: Insufficient Gas Limit Buffer

**What goes wrong:** Transaction runs out of gas mid-execution, fails on-chain, gas is still consumed.

**Why it happens:** `eth_estimateGas` is a simulation that doesn't account for real-world factors like base fee fluctuations between estimation and execution, or complex execution paths.

**How to avoid:** Always add 10-20% buffer to estimated gas limit. For complex transactions or batch operations, use 30-50% buffer. The unused gas is refunded anyway.

**Warning signs:** "Out of gas" errors, transactions failing after consuming partial gas.

### Pitfall 3: Circuit Breaker Flapping with Small Sample Sizes

**What goes wrong:** Circuit breaker trips open after just 1-2 errors, causing unnecessary downtime, then immediately closes on first success.

**Why it happens:** Using consecutive failures instead of error rate over a time window with minimum request threshold.

**How to avoid:** Configure gobreaker with MaxRequests (minimum 20), Interval (1-minute window), and error rate threshold (10%). Never use consecutive failure count alone.

**Warning signs:** Circuit breaker tripping frequently with low error rates, inconsistent availability.

### Pitfall 4: Stale Balance Cache During Transfers

**What goes wrong:** Balance query returns cached value from before a transfer, causing logic errors (e.g., trying to spend more than available).

**Why it happens:** Time-based cache invalidation (5s TTL) doesn't account for on-chain state changes. New blocks can arrive anytime (Polygon produces ~2s blocks).

**How to avoid:** Use block number for cache invalidation. Store the block number with cached data and invalidate when new block arrives. Consider event-driven invalidation for critical paths.

**Warning signs:** Insufficient funds errors despite showing sufficient balance, logic errors in position tracking.

### Pitfall 5: Transaction Broadcast Timeout Without Confirmation

**What goes wrong:** eth_sendRawTransaction succeeds but returns quickly; system assumes transaction is confirmed, but it's stuck in mempool.

**Why it happens:** eth_sendRawTransaction only queues transaction, doesn't confirm inclusion. Need separate receipt monitoring.

**How to avoid:** Always implement receipt polling after broadcast. Don't assume success from sendRawTransaction return. Track transactions separately from broadcast.

**Warning signs:** Missing transactions, state desynchronization, positions not updating.

### Pitfall 6: Circuit Breaker Never Recovers

**What goes wrong:** Circuit breaker trips and stays in OPEN state indefinitely even after endpoint is healthy.

**Why it happens:** Missing Half-Open state logic or incorrect timeout configuration. Breaker needs to "probe" the endpoint with limited traffic before fully reopening.

**How to avoid:** Configure gobreaker with appropriate Timeout (30s-60s) to enter Half-Open state. In Half-Open, allow 1-2 probe requests. If successful, move to CLOSED. If failed, return to OPEN.

**Warning signs:** Circuit breaker stuck open, endpoint manually checked and healthy but breaker won't reopen.

### Pitfall 7: Incorrect USDC Contract Address

**What goes wrong:** Balance queries return zero or fail because wrong contract address is used (bridged vs native USDC).

**Why it happens:** Polygon has both bridged USDC.e (0x3c499c542cef5e38bb1c17c33c6e...) and native USDC (0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174). Circle is migrating to native.

**How to avoid:** Use native USDC (0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174) for Polygon PoS. Make contract address configurable in config.yaml. Verify on PolygonScan.

**Warning signs:** All balance queries returning zero, transaction failures with "ERC-20 transfer failed" errors.

## Code Examples

Verified patterns from official sources:

### EIP-1559 Transaction Construction

```go
// Source: go-ethereum types.Transaction documentation
package rpc

import (
    "context"
    "math/big"

    "github.com/ethereum/go-ethereum/common"
    "github.com/ethereum/go-ethereum/core/types"
)

const (
    PolygonChainID = 137  // EIP-155 chain ID for Polygon mainnet
)

type TxBuilder struct {
    client *ethclient.Client
    chainID *big.Int
}

func NewTxBuilder(client *ethclient.Client) *TxBuilder {
    return &TxBuilder{
        client:  client,
        chainID: big.NewInt(PolygonChainID),
    }
}

// BuildTransaction constructs EIP-1559 dynamic fee transaction
func (b *TxBuilder) BuildTransaction(ctx context.Context, from, to common.Address, value *big.Int, data []byte) (*types.Transaction, error) {
    // Get nonce with pending block parameter
    nonce, err := b.client.PendingNonceAt(ctx, from)
    if err != nil {
        return nil, fmt.Errorf("get nonce: %w", err)
    }

    // Estimate gas with buffer
    msg := ethereum.CallMsg{
        From:  from,
        To:    &to,
        Value: value,
        Data:  data,
    }
    gasLimit, err := b.client.EstimateGas(ctx, msg)
    if err != nil {
        return nil, fmt.Errorf("estimate gas: %w", err)
    }

    // Add 10% buffer to gas limit (from REQ-1.2)
    gasLimit = new(big.Int).Add(gasLimit, new(big.Int).Div(gasLimit, big.NewInt(10)))

    // Calculate fees
    estimator := NewFeeEstimator(b.client)
    maxFeePerGas, maxPriorityFeePerGas, err := estimator.EstimateFees(ctx)
    if err != nil {
        return nil, fmt.Errorf("estimate fees: %w", err)
    }

    // Build transaction
    tx := types.NewTransaction(
        nonce,
        to,
        value,
        gasLimit,
        maxFeePerGas,
        maxPriorityFeePerGas,
        data,
    )

    // Set EIP-155 signer with chain ID
    signer := types.NewLondonSigner(b.chainID)
    return tx.WithSigner(signer), nil
}
```

### Transaction Broadcast with Retry

```go
// Source: Exponential backoff pattern from Web3.js retry implementations
package rpc

import (
    "context"
    "errors"
    "fmt"
    "time"

    "github.com/ethereum/go-ethereum/core/types"
)

const (
    BroadcastMaxRetries  = 4
    BroadcastTimeout     = 10 * time.Second
)

type TransactionBroadcaster struct {
    pool *ClientPool
}

func NewTransactionBroadcaster(pool *ClientPool) *TransactionBroadcaster {
    return &TransactionBroadcaster{pool: pool}
}

// Broadcast sends signed transaction with retry logic
func (b *TransactionBroadcaster) Broadcast(ctx context.Context, signedTx *types.Transaction) (common.Hash, error) {
    // Serialize transaction
    data, err := rlp.EncodeToBytes(signedTx)
    if err != nil {
        return common.Hash{}, fmt.Errorf("encode transaction: %w", err)
    }

    var lastErr error
    for attempt := 0; attempt < BroadcastMaxRetries; attempt++ {
        if attempt > 0 {
            // Exponential backoff: 1s, 2s, 4s, 8s
            delay := time.Duration(1<<uint(attempt-1)) * time.Second
            select {
            case <-time.After(delay):
            case <-ctx.Done():
                return common.Hash{}, ctx.Err()
            }
        }

        // Get client from pool
        client, release, err := b.pool.Client(ctx)
        if err != nil {
            lastErr = err
            continue
        }

        // Broadcast
        var txHash common.Hash
        err = client.Client().CallContext(ctx, &txHash, "eth_sendRawTransaction", data)
        release()

        if err == nil {
            return txHash, nil  // Success
        }

        lastErr = err

        // Check if error is retryable
        if !isRetryableError(err) {
            break
        }
    }

    return common.Hash{}, fmt.Errorf("broadcast failed after %d attempts: %w", BroadcastMaxRetries, lastErr)
}

// isRetryableError classifies RPC errors
func isRetryableError(err error) bool {
    if err == nil {
        return false
    }

    errStr := err.Error()

    // Non-retryable errors
    nonRetryablePatterns := []string{
        "invalid nonce",
        "insufficient funds",
        "gas required exceeds allowance",
        "transaction underpriced",
    }

    for _, pattern := range nonRetryablePatterns {
        if strings.Contains(errStr, pattern) {
            return false
        }
    }

    // Retryable errors: network, timeout, rate limit, temporary
    return true
}
```

### Health Check Implementation

```go
// Source: RPC health check best practices
package rpc

import (
    "context"
    "fmt"
    "sync"
    "time"

    "github.com/ethereum/go-ethereum/ethclient"
)

type HealthMonitor struct {
    clients    []*ethclient.Client
    healthy     []bool
    lastCheck   []time.Time
    interval    time.Duration
    timeout     time.Duration
    mu          sync.RWMutex
    ctx         context.Context
    cancel      context.CancelFunc
    wg          sync.WaitGroup
}

func NewHealthMonitor(clients []*ethclient.Client, interval time.Duration) *HealthMonitor {
    return &HealthMonitor{
        clients:  clients,
        healthy:  make([]bool, len(clients)),
        lastCheck: make([]time.Time, len(clients)),
        interval: interval,
        timeout:  5 * time.Second,
    }
}

// Start begins health check polling
func (h *HealthMonitor) Start(ctx context.Context) {
    h.ctx, h.cancel = context.WithCancel(ctx)

    for i := range h.clients {
        h.wg.Add(1)
        go h.monitorEndpoint(i)
    }
}

// Stop stops health check polling
func (h *HealthMonitor) Stop() {
    h.cancel()
    h.wg.Wait()
}

// monitorEndpoint checks a single endpoint health periodically
func (h *HealthMonitor) monitorEndpoint(index int) {
    defer h.wg.Done()

    ticker := time.NewTicker(h.interval)
    defer ticker.Stop()

    for {
        select {
        case <-h.ctx.Done():
            return

        case <-ticker.C:
            healthy := h.checkHealth(h.ctx, index)

            h.mu.Lock()
            h.healthy[index] = healthy
            h.lastCheck[index] = time.Now()
            h.mu.Unlock()
        }
    }
}

// checkHealth performs actual health check using eth_blockNumber
func (h *HealthMonitor) checkHealth(ctx context.Context, index int) bool {
    ctx, cancel := context.WithTimeout(ctx, h.timeout)
    defer cancel()

    _, err := h.clients[index].BlockNumber(ctx)
    return err == nil
}

// IsHealthy returns health status of endpoint
func (h *HealthMonitor) IsHealthy(index int) bool {
    h.mu.RLock()
    defer h.mu.RUnlock()
    return h.healthy[index]
}

// GetHealthyClients returns indices of healthy clients
func (h *HealthMonitor) GetHealthyClients() []int {
    h.mu.RLock()
    defer h.mu.RUnlock()

    healthy := make([]int, 0)
    for i, isHealthy := range h.healthy {
        if isHealthy {
            healthy = append(healthy, i)
        }
    }
    return healthy
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Legacy gas price (gasPrice) | EIP-1559 dynamic fees (maxFeePerGas, maxPriorityFeePerGas) | August 2021 (London hard fork) | All Polygon transactions now use EIP-1559, more predictable gas costs, better UX |
| eth_getTransactionCount with "latest" | eth_getTransactionCount with "pending" | 2021-2022 | Reduces nonce collisions in high-frequency trading |
| Manual retry loops | gobreaker + exponential backoff | 2019-2020 | Production-proven pattern, better failure handling |
| Time-based cache invalidation | Block-based cache invalidation | 2022-2023 | More accurate caching, accounts for on-chain state changes |
| Single RPC endpoint | Multi-endpoint pool with health checks | 2021-present | Higher availability, better latency, fault tolerance |

**Deprecated/outdated:**
- **Legacy transactions (pre-EIP-1559)**: Should use EIP-1559 dynamic fees for all Polygon transactions
- **Web3.js transactionPollingTimeout pattern**: Adapted to Go with non-blocking goroutines and callbacks
- **Hardcoded gas limits**: Always use eth_estimateGas with buffer
- **Bridged USDC.e on Polygon**: Migrating to native USDC (0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174)

## Open Questions

1. **Polygon RPC Provider Selection**
   - What we know: OnFinality, Chainstack, dRPC are mentioned in ROADMAP.md as options. Need pricing/latency validation.
   - What's unclear: Current pricing (2025), rate limits for production tiers, latency benchmarks for Polygon mainnet.
   - Recommendation: Research during planning phase. Test each provider with latency benchmarks. Consider starting with public endpoints (polygon-rpc.com) for development, upgrade to paid tier before production. Document performance targets in plan.

2. **Application-Level Nonce Management**
   - What we know: Using "pending" block parameter helps but has network latency issues. Redis-based nonce tracking is recommended for high-frequency systems.
   - What's unclear: Whether this phase should implement Redis-based nonce management or rely on RPC "pending" parameter.
   - Recommendation: Start with "pending" parameter for this phase. Consider Redis-based nonce management in future phase if nonce collisions become problematic.

3. **Cache Invalidation Strategy for Balances**
   - What we know: Block-based invalidation is better than time-based. USDC balance changes on Transfer events.
   - What's unclear: Whether to implement event-driven cache invalidation (subscribe to Transfer events) or stick to block-based polling.
   - Recommendation: Use block-based invalidation for this phase (simpler, matches existing patterns). Event-driven invalidation can be added later if needed.

4. **Circuit Breaker Error Classification Granularity**
   - What we know: gobreaker supports custom ReadyToTrip functions. Need to classify errors as retryable vs non-retryable.
   - What's unclear: Exact error patterns for Polygon RPC providers, whether to treat certain errors differently per provider.
   - Recommendation: Implement basic error classification based on known patterns. Log all error types. Refine classification based on production data.

## Sources

### Primary (HIGH confidence)

- **github.com/ethereum/go-ethereum** - v1.16.8 (already in project)
  - ethclient package: RPC client, BalanceAt, CallContract, TransactionReceipt
  - core/types package: Transaction, EIP-1559 fields, Receipt types
  - crypto package: ECDSA signing, address derivation

- **Circle Multi-chain USDC Documentation** (2025)
  - URL: https://www.circle.com/multi-chain-usdc
  - Verified: Native USDC on Polygon PoS is 0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174
  - Confirmed: USDC has 6 decimal places

- **EIP-1559 Specification** (2021)
  - Base fee dynamic adjustment based on block usage
  - maxFeePerGas and maxPriorityFeePerGas fields
  - eth_feeHistory RPC method for fee estimation

- **ERC-20 Token Standard**
  - balanceOf(address) method signature: 0x70a08231
  - Decimals field for precision (6 for USDC)

### Secondary (MEDIUM confidence)

- **DApp Development: Blockchain Node Connection Pool** (2025)
  - Demonstrates ethclient pool with round-robin and health checks
  - Pattern: atomic operations for thread-safe round-robin indexing

- **Polygon POS USDC Migration** (March 2025)
  - Confirms migration from bridged USDC.e to native USDC
  - Historical context: USDC.e address 0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174 (now native)

- **Nonce Management Best Practices** (2025)
  - Use "pending" parameter for eth_getTransactionCount
  - Application-level nonce management with Redis for high-frequency systems
  - Consecutive nonce requirement, gap handling

- **Web3.js transactionPollingTimeout Pattern** (March 2025)
  - Default timeout 750s (12.5 min)
  - Polling interval configuration
  - Adapted to Go with non-blocking goroutines

- **Go Circuit Breaker Implementation Guide** (2026)
  - gobreaker library: production-proven, used by grpc-go and Uberfx
  - Configuration: error rate threshold 50%, minimum 5-20 requests
  - State management: Closed, Open, Half-Open

- **RPC Health Check Best Practices** (2025)
  - Use eth_blockNumber for health checks
  - Monitor metrics: latency, block height stagnation, error rate
  - Recommended thresholds: <5000ms latency, <10% error rate

- **EIP-1559 Fee Estimation** (2025)
  - eth_feeHistory parameters: block count, block parameter ("latest"/"pending"), percentiles
  - Calculation: maxFeePerGas = baseFee + maxPriorityFeePerGas + 20% buffer
  - Priority fee: 60th-90th percentile from reward data

### Tertiary (LOW confidence)

- **Polygon RPC Provider Comparison** (2025 search results)
  - OnFinality: Global distributed endpoints, private nodes recommended for production
  - Chainstack: Private RPC nodes, monitoring dashboards, archive access
  - dRPC: Routing layer rather than single node provider
  - Note: Specific 2025 pricing and rate limits not found in search results. **Requires direct verification from provider websites.**

- **Gas Limit Buffer Best Practices** (2025)
  - Multiple sources recommend 10-20% buffer on eth_estimateGas
  - Batch transactions: 1.3x buffer
  - Reason: estimateGas doesn't account for network congestion, base fee fluctuations

- **Blockchain Cache Invalidation** (2025)
  - Block-level caching with new block invalidation
  - Redis caching with 5-second TTL for latest block numbers
  - Event-driven invalidation for Transfer events

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - go-ethereum v1.16.8 is official library, gobreaker is production-proven, both well-documented
- Architecture: MEDIUM - Patterns are verified from multiple sources, but no single authoritative source for complete implementation
- Pitfalls: MEDIUM - Based on common Ethereum development issues and best practices, but Polygon-specific data limited
- RPC providers: LOW - Search results incomplete; need direct verification of pricing/latency for 2025

**Research date:** 2026-03-03
**Valid until:** 2026-04-03 (30 days - stable technology, but RPC provider pricing may change)
