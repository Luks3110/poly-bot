// Package config handles loading and validation of configuration for the arbitrage engine.
// Configuration is loaded from YAML files and environment variables.
// Sensitive credentials are read from environment variables only.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/frn-lucas/poly-bot/internal/domain"
	"gopkg.in/yaml.v3"
)

// Environment variable names for sensitive credentials.
const (
	EnvPolyPrivateKey  = "POLY_PRIVATE_KEY"
	EnvPolyRPCURL      = "POLY_RPC_URL"
	EnvKalshiAPIKey    = "KALSHI_API_KEY"
	EnvKalshiAPISecret = "KALSHI_API_SECRET"
)

// Default configuration values matching the spec.
const (
	DefaultMaxPositionPerMarket = 1000.0
	DefaultMaxGlobalExposure    = 10000.0
	DefaultMinSpreadPct         = 3.5
	DefaultSessionLossLimit     = 500.0

	DefaultMaxLatencyMs           = 200
	DefaultMaxConsecutiveFailures = 3

	DefaultPolyConfirmTimeout   = 30 * time.Second
	DefaultKalshiConfirmTimeout = 5 * time.Second

	DefaultMaxPriorityFeePerGas = 2_000_000_000 // 2 Gwei
	DefaultUSDCContractAddress  = "0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174"
	DefaultBalanceCacheTTL      = 5 * time.Second

	DefaultAuditDir      = "./audit"
	DefaultFlushInterval = 100 * time.Millisecond
	DefaultFlushCount    = 100
)

// Config holds the complete configuration for the arbitrage engine.
type Config struct {
	Risk           RiskConfig           `yaml:"risk"`
	CircuitBreaker CircuitBreakerConfig `yaml:"circuit_breaker"`
	Execution      ExecutionConfig      `yaml:"execution"`
	Audit          AuditConfig          `yaml:"audit"`
	Credentials    Credentials          `yaml:"-"` // Never in YAML, from env only
	Watchlist      []domain.MarketPair  `yaml:"-"` // Loaded from separate file
}

// RiskConfig holds risk management parameters.
type RiskConfig struct {
	MaxPositionPerMarket float64 `yaml:"max_position_per_market"`
	MaxGlobalExposure    float64 `yaml:"max_global_exposure"`
	MinSpreadPct         float64 `yaml:"min_spread_pct"`
	SessionLossLimit     float64 `yaml:"session_loss_limit"`
}

// CircuitBreakerConfig holds circuit breaker parameters.
type CircuitBreakerConfig struct {
	MaxLatencyMs           int `yaml:"max_latency_ms"`
	MaxConsecutiveFailures int `yaml:"max_consecutive_failures"`
}

// ExecutionConfig holds execution timing and transaction parameters.
type ExecutionConfig struct {
	PolyConfirmTimeout   time.Duration `yaml:"poly_confirm_timeout"`
	KalshiConfirmTimeout time.Duration `yaml:"kalshi_confirm_timeout"`

	// Gas parameters
	MaxPriorityFeePerGas uint64 `yaml:"max_priority_fee_per_gas"` // in wei, default: 2 Gwei

	// USDC parameters
	USDCContractAddress string        `yaml:"usdc_contract_address"` // USDC contract on Polygon
	BalanceCacheTTL     time.Duration `yaml:"balance_cache_ttl"`     // Cache TTL for balance queries
}

// AuditConfig holds audit logging parameters.
type AuditConfig struct {
	Dir           string        `yaml:"dir"`
	FlushInterval time.Duration `yaml:"flush_interval"`
	FlushCount    int           `yaml:"flush_count"`
}

// Credentials holds sensitive API credentials loaded from environment variables.
// These are never logged or serialized.
type Credentials struct {
	PolyPrivateKey  string
	PolyRPCURL      string
	KalshiAPIKey    string
	KalshiAPISecret string
}

// HasPolymarket returns true if Polymarket credentials are configured.
func (c Credentials) HasPolymarket() bool {
	return c.PolyPrivateKey != "" && c.PolyRPCURL != ""
}

// HasKalshi returns true if Kalshi credentials are configured.
func (c Credentials) HasKalshi() bool {
	return c.KalshiAPIKey != "" && c.KalshiAPISecret != ""
}

// watchlistFile represents the structure of watchlist.yaml.
type watchlistFile struct {
	Pairs []watchlistPair `yaml:"pairs"`
}

// watchlistPair represents a single pair entry in watchlist.yaml.
type watchlistPair struct {
	Label        string `yaml:"label"`
	PolymarketID string `yaml:"polymarket_id"`
	KalshiTicker string `yaml:"kalshi_ticker"`
}

// Option is a functional option for customizing config loading.
type Option func(*loadOptions)

// loadOptions holds options for the Load function.
type loadOptions struct {
	skipEnvVars       bool
	skipValidation    bool
	envGetter         func(string) string
	defaultsOnly      bool
	configOverrides   *Config
}

// WithSkipEnvVars skips loading credentials from environment variables.
// Useful for testing or when credentials are provided by other means.
func WithSkipEnvVars() Option {
	return func(o *loadOptions) {
		o.skipEnvVars = true
	}
}

// WithSkipValidation skips validation of required fields.
// Useful for testing partial configurations.
func WithSkipValidation() Option {
	return func(o *loadOptions) {
		o.skipValidation = true
	}
}

// WithEnvGetter provides a custom function for reading environment variables.
// Useful for testing without modifying the actual environment.
func WithEnvGetter(getter func(string) string) Option {
	return func(o *loadOptions) {
		o.envGetter = getter
	}
}

// WithDefaultsOnly loads only default values without reading any files.
// Useful for testing or when using programmatic configuration.
func WithDefaultsOnly() Option {
	return func(o *loadOptions) {
		o.defaultsOnly = true
	}
}

// WithOverrides applies configuration overrides after loading from files.
// Non-zero values in the override config will replace loaded values.
func WithOverrides(overrides *Config) Option {
	return func(o *loadOptions) {
		o.configOverrides = overrides
	}
}

// Load reads configuration from YAML files and environment variables.
// configPath is the path to config.yaml, watchlistPath is the path to watchlist.yaml.
// Empty paths are allowed when using WithDefaultsOnly option.
func Load(configPath, watchlistPath string, opts ...Option) (*Config, error) {
	// Apply options
	options := &loadOptions{
		envGetter: os.Getenv,
	}
	for _, opt := range opts {
		opt(options)
	}

	// Start with defaults
	cfg := newDefaultConfig()

	// Load from files unless defaultsOnly
	if !options.defaultsOnly {
		if configPath != "" {
			if err := loadConfigFile(configPath, cfg); err != nil {
				return nil, fmt.Errorf("loading config file: %w", err)
			}
		}

		if watchlistPath != "" {
			pairs, err := loadWatchlistFile(watchlistPath)
			if err != nil {
				return nil, fmt.Errorf("loading watchlist file: %w", err)
			}
			cfg.Watchlist = pairs
		}
	}

	// Load credentials from environment
	if !options.skipEnvVars {
		cfg.Credentials = loadCredentials(options.envGetter)
	}

	// Apply overrides
	if options.configOverrides != nil {
		applyOverrides(cfg, options.configOverrides)
	}

	// Validate unless skipped
	if !options.skipValidation {
		if err := cfg.Validate(); err != nil {
			return nil, fmt.Errorf("validation failed: %w", err)
		}
	}

	return cfg, nil
}

// newDefaultConfig creates a Config with all default values.
func newDefaultConfig() *Config {
	return &Config{
		Risk: RiskConfig{
			MaxPositionPerMarket: DefaultMaxPositionPerMarket,
			MaxGlobalExposure:    DefaultMaxGlobalExposure,
			MinSpreadPct:         DefaultMinSpreadPct,
			SessionLossLimit:     DefaultSessionLossLimit,
		},
		CircuitBreaker: CircuitBreakerConfig{
			MaxLatencyMs:           DefaultMaxLatencyMs,
			MaxConsecutiveFailures: DefaultMaxConsecutiveFailures,
		},
		Execution: ExecutionConfig{
			PolyConfirmTimeout:   DefaultPolyConfirmTimeout,
			KalshiConfirmTimeout: DefaultKalshiConfirmTimeout,

			MaxPriorityFeePerGas: DefaultMaxPriorityFeePerGas,
			USDCContractAddress:  DefaultUSDCContractAddress,
			BalanceCacheTTL:      DefaultBalanceCacheTTL,
		},
		Audit: AuditConfig{
			Dir:           DefaultAuditDir,
			FlushInterval: DefaultFlushInterval,
			FlushCount:    DefaultFlushCount,
		},
	}
}

// loadConfigFile reads and parses the config YAML file.
func loadConfigFile(path string, cfg *Config) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("reading file: %w", err)
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return fmt.Errorf("parsing YAML: %w", err)
	}

	return nil
}

// loadWatchlistFile reads and parses the watchlist YAML file.
func loadWatchlistFile(path string) ([]domain.MarketPair, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading file: %w", err)
	}

	var wf watchlistFile
	if err := yaml.Unmarshal(data, &wf); err != nil {
		return nil, fmt.Errorf("parsing YAML: %w", err)
	}

	pairs := make([]domain.MarketPair, 0, len(wf.Pairs))
	for _, p := range wf.Pairs {
		pairs = append(pairs, domain.MarketPair{
			Label:        p.Label,
			PolymarketID: p.PolymarketID,
			KalshiTicker: p.KalshiTicker,
		})
	}

	return pairs, nil
}

// loadCredentials reads credentials from environment variables.
func loadCredentials(getenv func(string) string) Credentials {
	return Credentials{
		PolyPrivateKey:  getenv(EnvPolyPrivateKey),
		PolyRPCURL:      getenv(EnvPolyRPCURL),
		KalshiAPIKey:    getenv(EnvKalshiAPIKey),
		KalshiAPISecret: getenv(EnvKalshiAPISecret),
	}
}

// applyOverrides applies non-zero values from overrides to cfg.
func applyOverrides(cfg, overrides *Config) {
	// Risk overrides
	if overrides.Risk.MaxPositionPerMarket != 0 {
		cfg.Risk.MaxPositionPerMarket = overrides.Risk.MaxPositionPerMarket
	}
	if overrides.Risk.MaxGlobalExposure != 0 {
		cfg.Risk.MaxGlobalExposure = overrides.Risk.MaxGlobalExposure
	}
	if overrides.Risk.MinSpreadPct != 0 {
		cfg.Risk.MinSpreadPct = overrides.Risk.MinSpreadPct
	}
	if overrides.Risk.SessionLossLimit != 0 {
		cfg.Risk.SessionLossLimit = overrides.Risk.SessionLossLimit
	}

	// CircuitBreaker overrides
	if overrides.CircuitBreaker.MaxLatencyMs != 0 {
		cfg.CircuitBreaker.MaxLatencyMs = overrides.CircuitBreaker.MaxLatencyMs
	}
	if overrides.CircuitBreaker.MaxConsecutiveFailures != 0 {
		cfg.CircuitBreaker.MaxConsecutiveFailures = overrides.CircuitBreaker.MaxConsecutiveFailures
	}

	// Execution overrides
	if overrides.Execution.PolyConfirmTimeout != 0 {
		cfg.Execution.PolyConfirmTimeout = overrides.Execution.PolyConfirmTimeout
	}
	if overrides.Execution.KalshiConfirmTimeout != 0 {
		cfg.Execution.KalshiConfirmTimeout = overrides.Execution.KalshiConfirmTimeout
	}
	if overrides.Execution.MaxPriorityFeePerGas != 0 {
		cfg.Execution.MaxPriorityFeePerGas = overrides.Execution.MaxPriorityFeePerGas
	}
	if overrides.Execution.USDCContractAddress != "" {
		cfg.Execution.USDCContractAddress = overrides.Execution.USDCContractAddress
	}
	if overrides.Execution.BalanceCacheTTL != 0 {
		cfg.Execution.BalanceCacheTTL = overrides.Execution.BalanceCacheTTL
	}

	// Audit overrides
	if overrides.Audit.Dir != "" {
		cfg.Audit.Dir = overrides.Audit.Dir
	}
	if overrides.Audit.FlushInterval != 0 {
		cfg.Audit.FlushInterval = overrides.Audit.FlushInterval
	}
	if overrides.Audit.FlushCount != 0 {
		cfg.Audit.FlushCount = overrides.Audit.FlushCount
	}

	// Watchlist overrides
	if len(overrides.Watchlist) > 0 {
		cfg.Watchlist = overrides.Watchlist
	}

	// Credentials overrides
	if overrides.Credentials.PolyPrivateKey != "" {
		cfg.Credentials.PolyPrivateKey = overrides.Credentials.PolyPrivateKey
	}
	if overrides.Credentials.PolyRPCURL != "" {
		cfg.Credentials.PolyRPCURL = overrides.Credentials.PolyRPCURL
	}
	if overrides.Credentials.KalshiAPIKey != "" {
		cfg.Credentials.KalshiAPIKey = overrides.Credentials.KalshiAPIKey
	}
	if overrides.Credentials.KalshiAPISecret != "" {
		cfg.Credentials.KalshiAPISecret = overrides.Credentials.KalshiAPISecret
	}
}

// Validate checks that the configuration is valid for operation.
func (c *Config) Validate() error {
	var errs []error

	// Validate credentials
	if !c.Credentials.HasPolymarket() && !c.Credentials.HasKalshi() {
		errs = append(errs, errors.New("at least one exchange must have credentials configured"))
	}

	// Validate risk parameters
	if c.Risk.MaxPositionPerMarket <= 0 {
		errs = append(errs, errors.New("risk.max_position_per_market must be positive"))
	}
	if c.Risk.MaxGlobalExposure <= 0 {
		errs = append(errs, errors.New("risk.max_global_exposure must be positive"))
	}
	if c.Risk.MinSpreadPct < 0 {
		errs = append(errs, errors.New("risk.min_spread_pct must be non-negative"))
	}
	if c.Risk.SessionLossLimit <= 0 {
		errs = append(errs, errors.New("risk.session_loss_limit must be positive"))
	}

	// Validate circuit breaker
	if c.CircuitBreaker.MaxLatencyMs <= 0 {
		errs = append(errs, errors.New("circuit_breaker.max_latency_ms must be positive"))
	}
	if c.CircuitBreaker.MaxConsecutiveFailures <= 0 {
		errs = append(errs, errors.New("circuit_breaker.max_consecutive_failures must be positive"))
	}

	// Validate execution
	if c.Execution.PolyConfirmTimeout <= 0 {
		errs = append(errs, errors.New("execution.poly_confirm_timeout must be positive"))
	}
	if c.Execution.KalshiConfirmTimeout <= 0 {
		errs = append(errs, errors.New("execution.kalshi_confirm_timeout must be positive"))
	}
	if c.Execution.MaxPriorityFeePerGas == 0 {
		errs = append(errs, errors.New("execution.max_priority_fee_per_gas must be positive"))
	}
	if c.Execution.USDCContractAddress == "" {
		errs = append(errs, errors.New("execution.usdc_contract_address must be set"))
	}
	// Validate USDC contract address format (must start with 0x and be 42 characters)
	if len(c.Execution.USDCContractAddress) != 42 || !strings.HasPrefix(c.Execution.USDCContractAddress, "0x") {
		errs = append(errs, errors.New("execution.usdc_contract_address must be a valid Ethereum address (42 chars, starts with 0x)"))
	}
	if c.Execution.BalanceCacheTTL <= 0 {
		errs = append(errs, errors.New("execution.balance_cache_ttl must be positive"))
	}

	// Validate audit
	if c.Audit.Dir == "" {
		errs = append(errs, errors.New("audit.dir must be set"))
	}
	if c.Audit.FlushInterval <= 0 {
		errs = append(errs, errors.New("audit.flush_interval must be positive"))
	}
	if c.Audit.FlushCount <= 0 {
		errs = append(errs, errors.New("audit.flush_count must be positive"))
	}

	// Validate watchlist pairs
	for i, pair := range c.Watchlist {
		if !pair.IsValid() {
			errs = append(errs, fmt.Errorf("watchlist pair %d is invalid: %s", i, pair))
		}
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	return nil
}

// Default returns a Config with all default values and no credentials.
// Useful for testing without file I/O.
func Default() *Config {
	return newDefaultConfig()
}
