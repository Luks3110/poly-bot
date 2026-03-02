# Coding Conventions

**Analysis Date:** 2026-03-02

## Naming Patterns

**Files:**
- Go source files use snake_case: `types.go`, `config.go`, `dutchbook.go`
- Test files append `_test.go`: `types_test.go`, `config_test.go`
- Package directories use lowercase: `internal/domain`, `internal/config`

**Functions:**
- Public functions use PascalCase: `IsValid()`, `String()`, `Run()`, `Load()`
- Private functions use camelCase: `loadConfigFile()`, `processTick()`, `getOrCreateState()`
- Method receivers: pointer receivers for mutable structs, value receivers for immutable
  ```go
  func (t *MarketTick) IsValid() bool { ... } // Mutable
  func (t MarketTick) String() string { ... }  // Immutable
  ```

**Variables:**
- Local variables: camelCase: `minSpreadPct`, `currentState`, `tickChan`
- Package-level variables: camelCase: `outcomeYes`, `exchangePolymarket`
- Loop variables: short, single-letter when appropriate: `t`, `i`, `ok`

**Constants:**
- Grouped by type with comments: `const ( ... )`
- Uses named constants: `OutcomeYes = "YES"`, `OrderStatusFilled = "filled"`
- No magic numbers: defined as constants with descriptive names

**Types:**
- Struct names: PascalCase: `MarketTick`, `MarketPair`, `Config`
- Interface names: PascalCase with -er suffix: `Exchange`, `Strategy`
- Type aliases: PascalCase for meaningful types

## Code Style

**Formatting:**
- Standard Go formatting with `gofmt`
- 4-space indentation (tabs not used)
- Maximum line length: 80-100 characters (some exceeded in test data)
- Braces on same line for control statements: `if { ... }`

**Documentation:**
- Package comments describe purpose and patterns
- Struct/interface comments explain key abstractions
- Method comments explain behavior, parameters, return values
- Comments explain complex algorithms (e.g., Dutch Book calculation)
- JSDoc/TSDoc style for public interfaces

**Import Organization:**
```go
import (
    "context"
    "sync"
    "time"

    "gopkg.in/yaml.v3"
    "github.com/frn-lucas/poly-bot/internal/domain"
)
```
1. Standard library
2. Third-party imports
3. Local imports

## Error Handling

**Pattern:**
- Multiple return values: `(value, error)`
- Errors wrapped with context: `fmt.Errorf("loading config file: %w", err)`
- Nil check before error handling: `if err != nil { ... }`
- Specific error types for common failures

**Error Handling Patterns:**
```go
// Configuration loading with detailed error context
func Load(configPath, watchlistPath string, opts ...Option) (*Config, error) {
    if err := loadConfigFile(configPath, cfg); err != nil {
        return nil, fmt.Errorf("loading config file: %w", err)
    }
    return cfg, nil
}

// Validation errors collected and joined
func (c *Config) Validate() error {
    var errs []error
    if c.Risk.MaxPositionPerMarket <= 0 {
        errs = append(errs, errors.New("risk.max_position_per_market must be positive"))
    }
    return errors.Join(errs...)
}
```

## Logging

**Framework:** Standard library `log` and custom audit system
**Patterns:**
- Structured logging with JSONL format in audit system
- Debug-level logging for state changes and flow tracking
- Error logging for validation failures and critical issues
- Audit logging for all market data and execution events

## Comments

**When to Comment:**
- Complex business logic (e.g., Dutch Book calculation)
- Configuration loading and validation rationale
- State management and concurrency patterns
- Data flow between goroutines
- Error handling strategy decisions

**Comment Style:**
- Complete sentences for standalone comments
- Explanatory comments before complex code blocks
- TODO/FIXME comments for known improvements
- No redundant comments for obvious operations

## Function Design

**Size:** Generally 10-50 lines, single responsibility
**Parameters:** 3-5 parameters max, structs for complex data
**Return Values:** Single return value for success, multiple with error
**Method Selection:** Value receiver for read-only, pointer for mutation

## Module Design

**Exports:** Minimal public interface, internal implementation details
**Barrel Files:** Not used, direct imports preferred
**Interface Segregation:** Small, focused interfaces
**Dependency Injection:** Functional options pattern for configuration

**Functional Options Pattern:**
```go
func WithSkipEnvVars() Option {
    return func(o *loadOptions) {
        o.skipEnvVars = true
    }
}

func Load(configPath, watchlistPath string, opts ...Option) (*Config, error) {
    // Apply options
    for _, opt := range opts {
        opt(options)
    }
}
```

## Key Files with Examples

**Domain Types:** `internal/domain/types.go`
- Clean business logic with validation methods
- JSON serialization for audit logging
- String methods for debugging

**Configuration:** `internal/config/config.go`
- Functional options pattern for loading
- Environment variable integration
- Validation with comprehensive error reporting

**Strategy Pattern:** `internal/strategy/dutchbook.go`
- Interface-based design
- Concurrent state management with sync.RWMutex
- Channel-based data flow

*Convention analysis: 2026-03-02*