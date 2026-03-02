# Testing Patterns

**Analysis Date:** 2026-03-02

## Test Framework

**Runner:**
- Go built-in `testing` package
- No external test framework (no testify, mock, etc.)
- Test files co-located with source files

**Config:**
- No separate test configuration files
- Standard Go test discovery and execution
- Race detection enabled for concurrent tests: `go test -race ./...`

**Run Commands:**
```bash
# Run all tests
go test ./...

# Run tests with verbose output
go test ./... -v

# Run tests for specific package
go test ./internal/domain -v

# Run tests with race detector
go test -race ./...

# Run tests with coverage
go test -cover ./...

# Run specific test file
go test ./internal/domain -v -run TestMarketTick
```

## Test File Organization

**Location:**
- Co-located with source files: `internal/domain/types_test.go`
- Test files in same directory as implementation
- No separate test directories

**Naming:**
- Test files: `*_test.go`
- Test functions: `Test*[Component]_[Scenario]_[Expected]`
  - `TestMarketTick_IsValid`
  - `TestOpportunity_JSONRoundTrip`
  - `TestLoadWithDefaultsOnly`
  - `TestOrderRequest_Validate`

**Structure:**
- Tests organized by component/function
- Table-driven tests for multiple scenarios
- Helper functions in test files for common utilities

## Test Structure

**Suite Organization:**
```go
func TestMarketTick_IsValid(t *testing.T) {
    tests := []struct {
        name  string
        tick  MarketTick
        valid bool
    }{
        {name: "zero value", tick: MarketTick{}, valid: false},
        {name: "valid YES", tick: MarketTick{EventID: "test", Outcome: OutcomeYes, Exchange: ExchangePolymarket}, valid: true},
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            if got := tt.tick.IsValid(); got != tt.valid {
                t.Errorf("IsValid() = %v, want %v", got, tt.valid)
            }
        })
    }
}
```

**Setup/Teardown:**
- No global test state
- Temporary directories for file-based tests
- Test-specific cleanup with `defer`

**Patterns:**
- Test-first approach evident in type validations
- Comprehensive test coverage for business logic
- Edge case testing (zero values, invalid inputs)
- Integration testing for configuration loading

## Mocking

**Framework:** No external mocking framework
**Approach:**
- Interface stubs for testing
- Test-specific implementations
- Manual mocking when needed

**Mocking Patterns:**
```go
// Test with fake environment getter
func TestLoadWithEnvGetter(t *testing.T) {
    fakeEnv := map[string]string{
        EnvPolyPrivateKey: "test-private-key",
        EnvPolyRPCURL:     "https://test-rpc.example.com",
    }

    cfg, err := Load("", "",
        WithDefaultsOnly(),
        WithEnvGetter(func(key string) string { return fakeEnv[key] }),
        WithSkipValidation(),
    )
    // Test behavior
}
```

**What to Mock:**
- File system operations (temp directories)
- Environment variables
- External dependencies (minimal in codebase)

**What NOT to Mock:**
- Core business logic
- Data structures and their methods
- Validation logic

## Fixtures and Factories

**Test Data:**
- Inline test data in table-driven tests
- Helper functions for complex test objects
- No separate fixture files

**Test Data Patterns:**
```go
// JSON serialization test data
tick := MarketTick{
    EventID:   "event-123",
    Outcome:   OutcomeYes,
    BidPrice:  0.55,
    AskPrice:  0.57,
    BidSize:   1000.0,
    AskSize:   500.0,
    Exchange:  ExchangePolymarket,
    Timestamp: time.Date(2025, 1, 30, 12, 0, 0, 0, time.UTC),
}
```

**Location:** Test-specific data declared within test functions

## Coverage

**Requirements:** Comprehensive coverage for critical paths
**Target Areas:**
- Domain type validation methods
- Configuration loading and validation
- Exchange interface methods
- Strategy logic (Dutch Book, Cross Venue)

**View Coverage:**
```bash
# Generate coverage report
go test -cover ./...

# Generate coverage profile
go test -coverprofile=coverage.out ./...

# View coverage HTML
go test -cover -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

**Coverage Patterns:**
- High coverage for validation logic
- Comprehensive testing of edge cases
- Testing for concurrent code patterns
- JSON serialization round-trip tests

## Test Types

**Unit Tests:**
- Focus on individual methods and functions
- Table-driven testing for validation
- Zero-value testing for all types
- Mock external dependencies minimally

**Integration Tests:**
- Configuration loading from files
- YAML parsing and validation
- Environment variable integration
- Watchlist loading and processing

**E2E Tests:** Limited, mostly data flow validation

## Common Patterns

**Async Testing:**
```go
// Test for context cancellation
func TestRun_Cancellation(t *testing.T) {
    ctx, cancel := context.WithCancel(context.Background())
    defer cancel()

    tickChan := make(chan domain.MarketTick)
    oppChan := make(chan domain.Opportunity, 10)

    // Start scanner and cancel after delay
    go func() {
        time.Sleep(10 * time.Millisecond)
        cancel()
    }()

    scanner := NewDutchBookScanner(3.5, pairs)
    scanner.Run(ctx, tickChan, oppChan)
}
```

**Error Testing:**
```go
// Test error handling and validation
func TestValidation(t *testing.T) {
    tests := []struct {
        name    string
        modify  func(*Config)
        wantErr bool
    }{
        {name: "valid config", modify: func(c *Config) {}, wantErr: false},
        {name: "invalid spread pct", modify: func(c *Config) { c.Risk.MinSpreadPct = -1 }, wantErr: true},
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            cfg := Default()
            tt.modify(cfg)
            err := cfg.Validate()
            if (err != nil) != tt.wantErr {
                t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
            }
        })
    }
}
```

**Float Comparison Helper:**
```go
// Floating point equality with epsilon
func floatEquals(a, b float64) bool {
    const epsilon = 1e-9
    diff := a - b
    if diff < 0 {
        diff = -diff
    }
    return diff < epsilon
}
```

## Test Files Analysis

**Domain Tests (`internal/domain/types_test.go`):**
- 739 lines of comprehensive testing
- All core types tested thoroughly
- JSON serialization round-trip tests
- Zero-value handling
- Validation edge cases

**Config Tests (`internal/config/config_test.go`):**
- 532 lines covering loading logic
- All functional options tested
- Environment variable integration
- Error handling for malformed input
- Validation scenarios

**Exchange Tests (`internal/exchange/exchange_test.go`):**
- Order validation testing
- Error type testing
- String method validation

## Test Quality Indicators

**Strengths:**
- Comprehensive test coverage for core business logic
- Table-driven tests for multiple scenarios
- Edge case testing (zero values, invalid inputs)
- Proper error testing patterns
- Concurrent safety testing

**Areas for Improvement:**
- Limited mocking framework usage
- Some test files are large (739 lines for types)
- Integration tests could be expanded
- Property-based testing not present

*Testing analysis: 2026-03-02*