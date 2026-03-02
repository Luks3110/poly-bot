# Codebase Structure

**Analysis Date:** 2026-03-02

## Directory Layout

```
/home/lucas/projects/personal/poly-bot/
├── cmd/                           # Command-line applications
│   ├── loki-arb/                 # Main arbitrage engine
│   ├── backtest/                 # Backtesting framework
│   └── archive-analyzer/         # Historical data analysis
├── config/                       # Configuration files
│   ├── config.yaml               # Main configuration
│   ├── config-example.yaml       # Configuration template
│   ├── test-config.yaml          # Test configuration
│   └── watchlist.yaml            # Market watchlist
├── data/                         # Data storage and outputs
│   ├── collected/                # Collected historical data
│   ├── backtest/                 # Backtest results
│   └── filtered_4_ML/            # Filtered data for ML
├── docs/                         # Documentation
├── audit/                        # Runtime audit logs
├── internal/                     # Application source code
│   ├── domain/                   # Core business types
│   ├── config/                   # Configuration management
│   ├── exchange/                 # Exchange client implementations
│   │   ├── polymarket/           # Polymarket client
│   │   │   └── gamma/            # Gamma API client
│   │   └── kalshi/               # Kalshi client
│   ├── strategy/                 # Arbitrage strategies
│   ├── execution/                # Order execution
│   ├── risk/                     # Risk management
│   ├── audit/                    # Audit logging
│   └── backtest/                 # Backtesting framework
└── test/                         # Test utilities
```

## Directory Purposes

**`cmd/` - Application Entry Points:**
- Purpose: Main executable applications
- Contains: CLI argument parsing, main application logic
- Key files: `cmd/loki-arb/main.go`, `cmd/backtest/main.go`

**`internal/` - Core Application Code:**
- Purpose: Application business logic and implementations
- Contains: All non-public packages with actual functionality
- Key packages: `domain`, `exchange`, `strategy`, `execution`, `risk`

**`config/` - External Configuration:**
- Purpose: YAML configuration files and templates
- Contains: Runtime configuration, market watchlists
- Key files: `config.yaml`, `watchlist.yaml`

**`data/` - Data Storage:**
- Purpose: Historical data, backtest results, ML datasets
- Contains: JSONL tick data, processed outputs
- Structure: Daily file organization by market

**`docs/` - Documentation:**
- Purpose: Project documentation and guides
- Contains: Architecture docs, backtesting guide, API references

**`audit/` - Runtime Logs:**
- Purpose: JSONL audit logs with daily rotation
- Structure: `audit/YYYY-MM-DD/` directories

**`test/` - Test Utilities:**
- Purpose: Shared test fixtures and utilities
- Contains: Mock data, test helpers

## Key File Locations

**Entry Points:**
- `/home/lucas/projects/personal/poly-bot/cmd/loki-arb/main.go`: Main arbitrage engine
- `/home/lucas/projects/personal/poly-bot/cmd/backtest/main.go`: Backtesting CLI
- `/home/lucas/projects/personal/poly-bot/cmd/archive-analyzer/main.go`: Data analyzer

**Configuration:**
- `/home/lucas/projects/personal/poly-bot/config/config.yaml`: Main configuration
- `/home/lucas/projects/personal/poly-bot/config/watchlist.yaml`: Market pairs

**Core Logic:**
- `/home/lucas/projects/personal/poly-bot/internal/domain/types.go`: Business types
- `/home/lucas/projects/personal/poly-bot/internal/exchange/exchange.go`: Exchange interface
- `/home/lucas/projects/personal/poly-bot/internal/strategy/strategy.go`: Strategy interface
- `/home/lucas/projects/personal/poly-bot/internal/config/config.go`: Configuration loading

**Testing:**
- `/home/lucas/projects/personal/poly-bot/internal/strategy/dutchbook_test.go`: Strategy tests
- `/home/lucas/projects/personal/poly-bot/internal/exchange/kalshi/client_test.go`: Exchange tests

## Naming Conventions

**Files:**
- `*.go`: Go source files (snake_case for files, PascalCase for exported types)
- `*_test.go`: Unit test files
- `config.yaml`: Configuration files
- `watchlist.yaml`: Market pair definitions
- `*.jsonl`: JSON line data files

**Packages:**
- All lowercase: `domain`, `config`, `exchange`, `strategy`, `execution`, `risk`, `audit`
- No underscores, using natural language

**Types:**
- PascalCase: `MarketTick`, `MarketPair`, `Opportunity`, `Execution`
- Interface names: `Exchange`, `Strategy`

**Functions/Methods:**
- PascalCase for exported: `Subscribe()`, `PlaceOrder()`, `Run()`
- camelCase for internal: `isValid()`, `trySend()`, `updatePriceState()`

**Variables:**
- camelCase: `tickChan`, `oppChan`, `marketState`, `priceState`
- Channel names descriptive with direction: `inChan`, `outChan`, `tickChan`

## Where to Add New Code

**New Exchange Integration:**
- Implementation: `internal/exchange/[exchange-name]/client.go`
- Interface: `internal/exchange/exchange.go` (extend interface if needed)
- Tests: `internal/exchange/[exchange-name]/client_test.go`

**New Strategy:**
- Implementation: `internal/strategy/[strategy-name].go`
- Interface: `internal/strategy/strategy.go` (implement existing interface)
- Tests: `internal/strategy/[strategy-name]_test.go`

**New Market Pair:**
- Configuration: Add to `config/watchlist.yaml`
- No code changes needed - strategies use configuration

**New Risk Management Rule:**
- Implementation: `internal/risk/[rule].go`
- Integration: Update `internal/execution/manager.go`
- Tests: `internal/risk/[rule]_test.go`

**New Configuration Option:**
- Type: Add to `internal/config/config.go`
- Loading: Update `Load()` function and `applyOverrides()`
- Validation: Add `Validate()` checks

**New Audit Field:**
- Type: Add to domain types
- Logging: Update relevant components to emit new fields
- No structural changes needed (JSONL is flexible)

## Special Directories

**`data/filtered_4_ML/`:**
- Purpose: Machine learning dataset preparation
- Generated: Yes (by data collection scripts)
- Committed: No (large binary files)

**`audit/`:**
- Purpose: Runtime audit logs
- Generated: Yes (by running engine)
- Committed: No (rotated daily, archived separately)

**`internal/backtest/`:**
- Purpose: Historical data processing and simulation
- Generated: No (part of core application)
- Committed: Yes (contains framework code)

**`cmd/archive-analyzer/`:**
- Purpose: Historical data analysis utilities
- Generated: No (standalone tool)
- Committed: Yes

---

*Structure analysis: 2026-03-02*