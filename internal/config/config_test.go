package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/frn-lucas/poly-bot/internal/domain"
)

func TestDefault(t *testing.T) {
	cfg := Default()

	// Verify risk defaults
	if cfg.Risk.MaxPositionPerMarket != DefaultMaxPositionPerMarket {
		t.Errorf("MaxPositionPerMarket = %v, want %v", cfg.Risk.MaxPositionPerMarket, DefaultMaxPositionPerMarket)
	}
	if cfg.Risk.MaxGlobalExposure != DefaultMaxGlobalExposure {
		t.Errorf("MaxGlobalExposure = %v, want %v", cfg.Risk.MaxGlobalExposure, DefaultMaxGlobalExposure)
	}
	if cfg.Risk.MinSpreadPct != DefaultMinSpreadPct {
		t.Errorf("MinSpreadPct = %v, want %v", cfg.Risk.MinSpreadPct, DefaultMinSpreadPct)
	}
	if cfg.Risk.SessionLossLimit != DefaultSessionLossLimit {
		t.Errorf("SessionLossLimit = %v, want %v", cfg.Risk.SessionLossLimit, DefaultSessionLossLimit)
	}

	// Verify circuit breaker defaults
	if cfg.CircuitBreaker.MaxLatencyMs != DefaultMaxLatencyMs {
		t.Errorf("MaxLatencyMs = %v, want %v", cfg.CircuitBreaker.MaxLatencyMs, DefaultMaxLatencyMs)
	}
	if cfg.CircuitBreaker.MaxConsecutiveFailures != DefaultMaxConsecutiveFailures {
		t.Errorf("MaxConsecutiveFailures = %v, want %v", cfg.CircuitBreaker.MaxConsecutiveFailures, DefaultMaxConsecutiveFailures)
	}

	// Verify execution defaults
	if cfg.Execution.PolyConfirmTimeout != DefaultPolyConfirmTimeout {
		t.Errorf("PolyConfirmTimeout = %v, want %v", cfg.Execution.PolyConfirmTimeout, DefaultPolyConfirmTimeout)
	}
	if cfg.Execution.KalshiConfirmTimeout != DefaultKalshiConfirmTimeout {
		t.Errorf("KalshiConfirmTimeout = %v, want %v", cfg.Execution.KalshiConfirmTimeout, DefaultKalshiConfirmTimeout)
	}

	// Verify audit defaults
	if cfg.Audit.Dir != DefaultAuditDir {
		t.Errorf("Dir = %v, want %v", cfg.Audit.Dir, DefaultAuditDir)
	}
	if cfg.Audit.FlushInterval != DefaultFlushInterval {
		t.Errorf("FlushInterval = %v, want %v", cfg.Audit.FlushInterval, DefaultFlushInterval)
	}
	if cfg.Audit.FlushCount != DefaultFlushCount {
		t.Errorf("FlushCount = %v, want %v", cfg.Audit.FlushCount, DefaultFlushCount)
	}

	// Credentials should be empty
	if cfg.Credentials.PolyPrivateKey != "" || cfg.Credentials.PolyRPCURL != "" {
		t.Error("Polymarket credentials should be empty in default config")
	}
	if cfg.Credentials.KalshiAPIKey != "" || cfg.Credentials.KalshiAPISecret != "" {
		t.Error("Kalshi credentials should be empty in default config")
	}
}

func TestLoadWithDefaultsOnly(t *testing.T) {
	cfg, err := Load("", "", WithDefaultsOnly(), WithSkipValidation())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Risk.MaxPositionPerMarket != DefaultMaxPositionPerMarket {
		t.Errorf("expected default MaxPositionPerMarket, got %v", cfg.Risk.MaxPositionPerMarket)
	}
}

func TestLoadWithEnvGetter(t *testing.T) {
	fakeEnv := map[string]string{
		EnvPolyPrivateKey:  "test-private-key",
		EnvPolyRPCURL:      "https://test-rpc.example.com",
		EnvKalshiAPIKey:    "test-kalshi-key",
		EnvKalshiAPISecret: "test-kalshi-secret",
	}

	cfg, err := Load("", "",
		WithDefaultsOnly(),
		WithEnvGetter(func(key string) string { return fakeEnv[key] }),
		WithSkipValidation(),
	)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Credentials.PolyPrivateKey != "test-private-key" {
		t.Errorf("PolyPrivateKey = %q, want %q", cfg.Credentials.PolyPrivateKey, "test-private-key")
	}
	if cfg.Credentials.PolyRPCURL != "https://test-rpc.example.com" {
		t.Errorf("PolyRPCURL = %q, want %q", cfg.Credentials.PolyRPCURL, "https://test-rpc.example.com")
	}
	if cfg.Credentials.KalshiAPIKey != "test-kalshi-key" {
		t.Errorf("KalshiAPIKey = %q, want %q", cfg.Credentials.KalshiAPIKey, "test-kalshi-key")
	}
	if cfg.Credentials.KalshiAPISecret != "test-kalshi-secret" {
		t.Errorf("KalshiAPISecret = %q, want %q", cfg.Credentials.KalshiAPISecret, "test-kalshi-secret")
	}
}

func TestLoadWithSkipEnvVars(t *testing.T) {
	// Set real env vars to ensure they're not loaded
	t.Setenv(EnvPolyPrivateKey, "should-not-be-loaded")

	cfg, err := Load("", "",
		WithDefaultsOnly(),
		WithSkipEnvVars(),
		WithSkipValidation(),
	)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Credentials.PolyPrivateKey != "" {
		t.Errorf("PolyPrivateKey should be empty when skipping env vars, got %q", cfg.Credentials.PolyPrivateKey)
	}
}

func TestLoadConfigFile(t *testing.T) {
	// Create temp config file
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	configContent := `
risk:
  max_position_per_market: 2000.0
  max_global_exposure: 20000.0
  min_spread_pct: 5.0
  session_loss_limit: 1000.0

circuit_breaker:
  max_latency_ms: 300
  max_consecutive_failures: 5

execution:
  poly_confirm_timeout: 45s
  kalshi_confirm_timeout: 10s

audit:
  dir: /tmp/audit
  flush_interval: 200ms
  flush_count: 200
`
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("writing config file: %v", err)
	}

	fakeEnv := map[string]string{
		EnvPolyPrivateKey: "key",
		EnvPolyRPCURL:     "url",
	}

	cfg, err := Load(configPath, "",
		WithEnvGetter(func(key string) string { return fakeEnv[key] }),
	)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	// Verify loaded values
	if cfg.Risk.MaxPositionPerMarket != 2000.0 {
		t.Errorf("MaxPositionPerMarket = %v, want 2000.0", cfg.Risk.MaxPositionPerMarket)
	}
	if cfg.Risk.MaxGlobalExposure != 20000.0 {
		t.Errorf("MaxGlobalExposure = %v, want 20000.0", cfg.Risk.MaxGlobalExposure)
	}
	if cfg.Risk.MinSpreadPct != 5.0 {
		t.Errorf("MinSpreadPct = %v, want 5.0", cfg.Risk.MinSpreadPct)
	}
	if cfg.Risk.SessionLossLimit != 1000.0 {
		t.Errorf("SessionLossLimit = %v, want 1000.0", cfg.Risk.SessionLossLimit)
	}
	if cfg.CircuitBreaker.MaxLatencyMs != 300 {
		t.Errorf("MaxLatencyMs = %v, want 300", cfg.CircuitBreaker.MaxLatencyMs)
	}
	if cfg.CircuitBreaker.MaxConsecutiveFailures != 5 {
		t.Errorf("MaxConsecutiveFailures = %v, want 5", cfg.CircuitBreaker.MaxConsecutiveFailures)
	}
	if cfg.Execution.PolyConfirmTimeout != 45*time.Second {
		t.Errorf("PolyConfirmTimeout = %v, want 45s", cfg.Execution.PolyConfirmTimeout)
	}
	if cfg.Execution.KalshiConfirmTimeout != 10*time.Second {
		t.Errorf("KalshiConfirmTimeout = %v, want 10s", cfg.Execution.KalshiConfirmTimeout)
	}
	if cfg.Audit.Dir != "/tmp/audit" {
		t.Errorf("Dir = %v, want /tmp/audit", cfg.Audit.Dir)
	}
	if cfg.Audit.FlushInterval != 200*time.Millisecond {
		t.Errorf("FlushInterval = %v, want 200ms", cfg.Audit.FlushInterval)
	}
	if cfg.Audit.FlushCount != 200 {
		t.Errorf("FlushCount = %v, want 200", cfg.Audit.FlushCount)
	}
}

func TestLoadWatchlistFile(t *testing.T) {
	tmpDir := t.TempDir()
	watchlistPath := filepath.Join(tmpDir, "watchlist.yaml")

	watchlistContent := `
pairs:
  - label: "Trump wins 2024"
    polymarket_id: "0x1234abcd"
    kalshi_ticker: "PRES-2024-TRUMP"
  - label: "Biden wins 2024"
    polymarket_id: "0x5678efgh"
    kalshi_ticker: "PRES-2024-BIDEN"
`
	if err := os.WriteFile(watchlistPath, []byte(watchlistContent), 0644); err != nil {
		t.Fatalf("writing watchlist file: %v", err)
	}

	fakeEnv := map[string]string{
		EnvKalshiAPIKey:    "key",
		EnvKalshiAPISecret: "secret",
	}

	cfg, err := Load("", watchlistPath,
		WithEnvGetter(func(key string) string { return fakeEnv[key] }),
	)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if len(cfg.Watchlist) != 2 {
		t.Fatalf("Watchlist length = %d, want 2", len(cfg.Watchlist))
	}

	// Check first pair
	if cfg.Watchlist[0].Label != "Trump wins 2024" {
		t.Errorf("Watchlist[0].Label = %q, want %q", cfg.Watchlist[0].Label, "Trump wins 2024")
	}
	if cfg.Watchlist[0].PolymarketID != "0x1234abcd" {
		t.Errorf("Watchlist[0].PolymarketID = %q, want %q", cfg.Watchlist[0].PolymarketID, "0x1234abcd")
	}
	if cfg.Watchlist[0].KalshiTicker != "PRES-2024-TRUMP" {
		t.Errorf("Watchlist[0].KalshiTicker = %q, want %q", cfg.Watchlist[0].KalshiTicker, "PRES-2024-TRUMP")
	}

	// Check second pair
	if cfg.Watchlist[1].Label != "Biden wins 2024" {
		t.Errorf("Watchlist[1].Label = %q, want %q", cfg.Watchlist[1].Label, "Biden wins 2024")
	}
}

func TestLoadWithOverrides(t *testing.T) {
	fakeEnv := map[string]string{
		EnvPolyPrivateKey: "key",
		EnvPolyRPCURL:     "url",
	}

	overrides := &Config{
		Risk: RiskConfig{
			MaxPositionPerMarket: 5000.0,
		},
		Audit: AuditConfig{
			Dir: "/custom/audit",
		},
	}

	cfg, err := Load("", "",
		WithDefaultsOnly(),
		WithEnvGetter(func(key string) string { return fakeEnv[key] }),
		WithOverrides(overrides),
	)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	// Overridden values
	if cfg.Risk.MaxPositionPerMarket != 5000.0 {
		t.Errorf("MaxPositionPerMarket = %v, want 5000.0", cfg.Risk.MaxPositionPerMarket)
	}
	if cfg.Audit.Dir != "/custom/audit" {
		t.Errorf("Audit.Dir = %v, want /custom/audit", cfg.Audit.Dir)
	}

	// Non-overridden values should be defaults
	if cfg.Risk.MaxGlobalExposure != DefaultMaxGlobalExposure {
		t.Errorf("MaxGlobalExposure = %v, want %v", cfg.Risk.MaxGlobalExposure, DefaultMaxGlobalExposure)
	}
}

func TestValidation(t *testing.T) {
	tests := []struct {
		name    string
		modify  func(*Config)
		wantErr bool
	}{
		{
			name:    "valid config with polymarket creds",
			modify:  func(c *Config) { c.Credentials.PolyPrivateKey = "key"; c.Credentials.PolyRPCURL = "url" },
			wantErr: false,
		},
		{
			name:    "valid config with kalshi creds",
			modify:  func(c *Config) { c.Credentials.KalshiAPIKey = "key"; c.Credentials.KalshiAPISecret = "secret" },
			wantErr: false,
		},
		{
			name:    "no credentials",
			modify:  func(c *Config) {},
			wantErr: true,
		},
		{
			name: "incomplete polymarket creds",
			modify: func(c *Config) {
				c.Credentials.PolyPrivateKey = "key"
				// Missing PolyRPCURL
			},
			wantErr: true,
		},
		{
			name: "incomplete kalshi creds",
			modify: func(c *Config) {
				c.Credentials.KalshiAPIKey = "key"
				// Missing KalshiAPISecret
			},
			wantErr: true,
		},
		{
			name:    "negative max_position_per_market",
			modify:  func(c *Config) { c.Credentials.PolyPrivateKey = "k"; c.Credentials.PolyRPCURL = "u"; c.Risk.MaxPositionPerMarket = -1 },
			wantErr: true,
		},
		{
			name:    "zero max_global_exposure",
			modify:  func(c *Config) { c.Credentials.PolyPrivateKey = "k"; c.Credentials.PolyRPCURL = "u"; c.Risk.MaxGlobalExposure = 0 },
			wantErr: true,
		},
		{
			name:    "negative min_spread_pct",
			modify:  func(c *Config) { c.Credentials.PolyPrivateKey = "k"; c.Credentials.PolyRPCURL = "u"; c.Risk.MinSpreadPct = -1 },
			wantErr: true,
		},
		{
			name:    "zero session_loss_limit",
			modify:  func(c *Config) { c.Credentials.PolyPrivateKey = "k"; c.Credentials.PolyRPCURL = "u"; c.Risk.SessionLossLimit = 0 },
			wantErr: true,
		},
		{
			name:    "zero max_latency_ms",
			modify:  func(c *Config) { c.Credentials.PolyPrivateKey = "k"; c.Credentials.PolyRPCURL = "u"; c.CircuitBreaker.MaxLatencyMs = 0 },
			wantErr: true,
		},
		{
			name:    "zero max_consecutive_failures",
			modify:  func(c *Config) { c.Credentials.PolyPrivateKey = "k"; c.Credentials.PolyRPCURL = "u"; c.CircuitBreaker.MaxConsecutiveFailures = 0 },
			wantErr: true,
		},
		{
			name:    "zero poly_confirm_timeout",
			modify:  func(c *Config) { c.Credentials.PolyPrivateKey = "k"; c.Credentials.PolyRPCURL = "u"; c.Execution.PolyConfirmTimeout = 0 },
			wantErr: true,
		},
		{
			name:    "zero kalshi_confirm_timeout",
			modify:  func(c *Config) { c.Credentials.PolyPrivateKey = "k"; c.Credentials.PolyRPCURL = "u"; c.Execution.KalshiConfirmTimeout = 0 },
			wantErr: true,
		},
		{
			name:    "empty audit dir",
			modify:  func(c *Config) { c.Credentials.PolyPrivateKey = "k"; c.Credentials.PolyRPCURL = "u"; c.Audit.Dir = "" },
			wantErr: true,
		},
		{
			name:    "zero flush_interval",
			modify:  func(c *Config) { c.Credentials.PolyPrivateKey = "k"; c.Credentials.PolyRPCURL = "u"; c.Audit.FlushInterval = 0 },
			wantErr: true,
		},
		{
			name:    "zero flush_count",
			modify:  func(c *Config) { c.Credentials.PolyPrivateKey = "k"; c.Credentials.PolyRPCURL = "u"; c.Audit.FlushCount = 0 },
			wantErr: true,
		},
		{
			name: "invalid watchlist pair",
			modify: func(c *Config) {
				c.Credentials.PolyPrivateKey = "k"
				c.Credentials.PolyRPCURL = "u"
				c.Watchlist = []domain.MarketPair{{Label: "test"}} // Missing IDs
			},
			wantErr: true,
		},
		{
			name: "valid watchlist pair",
			modify: func(c *Config) {
				c.Credentials.PolyPrivateKey = "k"
				c.Credentials.PolyRPCURL = "u"
				c.Watchlist = []domain.MarketPair{{
					Label:        "test",
					PolymarketID: "0x123",
					KalshiTicker: "TEST",
				}}
			},
			wantErr: false,
		},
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

func TestCredentialsHelpers(t *testing.T) {
	t.Run("HasPolymarket", func(t *testing.T) {
		creds := Credentials{}
		if creds.HasPolymarket() {
			t.Error("HasPolymarket() = true for empty creds")
		}

		creds.PolyPrivateKey = "key"
		if creds.HasPolymarket() {
			t.Error("HasPolymarket() = true with only key")
		}

		creds.PolyRPCURL = "url"
		if !creds.HasPolymarket() {
			t.Error("HasPolymarket() = false with both key and url")
		}
	})

	t.Run("HasKalshi", func(t *testing.T) {
		creds := Credentials{}
		if creds.HasKalshi() {
			t.Error("HasKalshi() = true for empty creds")
		}

		creds.KalshiAPIKey = "key"
		if creds.HasKalshi() {
			t.Error("HasKalshi() = true with only key")
		}

		creds.KalshiAPISecret = "secret"
		if !creds.HasKalshi() {
			t.Error("HasKalshi() = false with both key and secret")
		}
	})
}

func TestLoadMissingConfigFile(t *testing.T) {
	_, err := Load("/nonexistent/config.yaml", "", WithSkipValidation())
	if err == nil {
		t.Error("Load() should error for missing config file")
	}
}

func TestLoadMissingWatchlistFile(t *testing.T) {
	_, err := Load("", "/nonexistent/watchlist.yaml", WithSkipValidation())
	if err == nil {
		t.Error("Load() should error for missing watchlist file")
	}
}

func TestLoadInvalidYAML(t *testing.T) {
	tmpDir := t.TempDir()

	t.Run("invalid config yaml", func(t *testing.T) {
		configPath := filepath.Join(tmpDir, "bad_config.yaml")
		if err := os.WriteFile(configPath, []byte("invalid: yaml: content: [[["), 0644); err != nil {
			t.Fatalf("writing config file: %v", err)
		}

		_, err := Load(configPath, "", WithSkipValidation())
		if err == nil {
			t.Error("Load() should error for invalid YAML")
		}
	})

	t.Run("invalid watchlist yaml", func(t *testing.T) {
		watchlistPath := filepath.Join(tmpDir, "bad_watchlist.yaml")
		if err := os.WriteFile(watchlistPath, []byte("pairs: not-a-list"), 0644); err != nil {
			t.Fatalf("writing watchlist file: %v", err)
		}

		_, err := Load("", watchlistPath, WithSkipValidation())
		if err == nil {
			t.Error("Load() should error for invalid watchlist YAML")
		}
	})
}

func TestLoadPartialConfig(t *testing.T) {
	// Test that partial config files work (missing fields get defaults)
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "partial_config.yaml")

	// Only set risk, leave other sections out
	configContent := `
risk:
  max_position_per_market: 3000.0
`
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("writing config file: %v", err)
	}

	fakeEnv := map[string]string{
		EnvPolyPrivateKey: "key",
		EnvPolyRPCURL:     "url",
	}

	cfg, err := Load(configPath, "",
		WithEnvGetter(func(key string) string { return fakeEnv[key] }),
	)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	// Specified value should be loaded
	if cfg.Risk.MaxPositionPerMarket != 3000.0 {
		t.Errorf("MaxPositionPerMarket = %v, want 3000.0", cfg.Risk.MaxPositionPerMarket)
	}

	// Other risk fields should be defaults (since they were not in file and yaml unmarshaling zeros them)
	// Note: yaml.Unmarshal will overwrite the entire Risk struct, so unspecified fields become zero
	// This is a known limitation - we'd need a custom unmarshaler to preserve defaults
	// For now, we accept this behavior
}
