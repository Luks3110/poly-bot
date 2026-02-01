// Package main provides the entry point for the loki-arb arbitrage engine.
// It wires up all components: configuration, audit logging, risk management,
// exchange clients, strategies, and execution.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/frn-lucas/poly-bot/internal/audit"
	"github.com/frn-lucas/poly-bot/internal/config"
	"github.com/frn-lucas/poly-bot/internal/domain"
	"github.com/frn-lucas/poly-bot/internal/exchange/kalshi"
	"github.com/frn-lucas/poly-bot/internal/exchange/polymarket"
	"github.com/frn-lucas/poly-bot/internal/execution"
	"github.com/frn-lucas/poly-bot/internal/risk"
	"github.com/frn-lucas/poly-bot/internal/strategy"
)

func main() {
	// Parse CLI flags
	configPath := flag.String("config", "config/config.yaml", "Path to config file")
	watchlistPath := flag.String("watchlist", "config/watchlist.yaml", "Path to watchlist file")
	flag.Parse()

	log.Printf("loki-arb: starting arbitrage engine")

	// Load configuration
	cfg, err := config.Load(*configPath, *watchlistPath)
	if err != nil {
		log.Fatalf("failed to load configuration: %v", err)
	}
	log.Printf("loki-arb: configuration loaded successfully")

	// Initialize audit logger
	auditCfg := audit.Config{
		Dir:           cfg.Audit.Dir,
		FlushInterval: cfg.Audit.FlushInterval,
		FlushCount:    cfg.Audit.FlushCount,
	}
	auditLogger, err := audit.New(auditCfg)
	if err != nil {
		log.Fatalf("failed to initialize audit logger: %v", err)
	}
	defer func() {
		if err := auditLogger.Close(); err != nil {
			log.Printf("error closing audit logger: %v", err)
		}
	}()
	log.Printf("loki-arb: audit logger initialized, writing to %s", cfg.Audit.Dir)

	// Create channels
	tickChan := make(chan domain.MarketTick, 1000)
	oppChan := make(chan domain.Opportunity, 100)

	// Initialize risk components
	circuitBreaker := risk.NewCircuitBreaker(cfg.Risk, cfg.CircuitBreaker, auditLogger)
	positionTracker := risk.NewPositionTracker(cfg.Risk)
	log.Printf("loki-arb: risk components initialized (min spread: %.2f%%, max position per market: $%.0f)",
		cfg.Risk.MinSpreadPct, cfg.Risk.MaxPositionPerMarket)

	// Initialize execution manager
	execManager := execution.NewManager(&cfg.Execution, circuitBreaker, positionTracker, auditLogger)
	log.Printf("loki-arb: execution manager initialized")

	// Extract market IDs from watchlist
	polyMarkets := make([]string, 0, len(cfg.Watchlist))
	kalshiMarkets := make([]string, 0, len(cfg.Watchlist))
	for _, pair := range cfg.Watchlist {
		if pair.PolymarketID != "" {
			polyMarkets = append(polyMarkets, pair.PolymarketID)
		}
		if pair.KalshiTicker != "" {
			kalshiMarkets = append(kalshiMarkets, pair.KalshiTicker)
		}
	}
	log.Printf("loki-arb: watchlist loaded with %d market pairs", len(cfg.Watchlist))

	// Initialize exchange clients
	var polyClient *polymarket.Client
	var kalshiClient *kalshi.Client

	if cfg.Credentials.HasPolymarket() {
		polyClient = polymarket.NewClient(cfg.Credentials.PolyRPCURL, cfg.Credentials.PolyPrivateKey)

		// Attempt to derive and log wallet address
		signer, err := execution.NewSigner(cfg.Credentials.PolyPrivateKey)
		if err == nil {
			log.Printf("loki-arb: Polymarket client initialized, wallet address: %s", signer.AddressHex())
		} else {
			log.Printf("loki-arb: Polymarket client initialized (could not derive address)")
		}
	}

	if cfg.Credentials.HasKalshi() {
		kalshiClient = kalshi.NewClient(cfg.Credentials.KalshiAPIKey, cfg.Credentials.KalshiAPISecret)
		log.Printf("loki-arb: Kalshi client initialized")
	}

	// Initialize strategies
	dutchBook := strategy.NewDutchBookScanner(cfg.Risk.MinSpreadPct, cfg.Watchlist)
	crossVenue := strategy.NewCrossVenueSpreader(cfg.Risk.MinSpreadPct, cfg.Watchlist)
	log.Printf("loki-arb: strategies initialized (dutch_book, cross_venue)")

	// Create context for cancellation
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Create WaitGroup for graceful shutdown
	var wg sync.WaitGroup

	// Create fan-out channels for strategies
	// Each strategy needs its own channel to receive ticks
	dutchBookChan := make(chan domain.MarketTick, 1000)
	crossVenueChan := make(chan domain.MarketTick, 1000)

	// Start tick fan-out goroutine
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(dutchBookChan)
		defer close(crossVenueChan)

		for {
			select {
			case <-ctx.Done():
				return
			case tick, ok := <-tickChan:
				if !ok {
					return
				}
				// Fan out to both strategy channels (non-blocking)
				select {
				case dutchBookChan <- tick:
				default:
					// Channel full, tick dropped
				}
				select {
				case crossVenueChan <- tick:
				default:
					// Channel full, tick dropped
				}
			}
		}
	}()

	// Start exchange subscriptions
	if polyClient != nil && len(polyMarkets) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			log.Printf("loki-arb: starting Polymarket subscription for %d markets", len(polyMarkets))
			if err := polyClient.Subscribe(ctx, polyMarkets, tickChan); err != nil {
				if ctx.Err() == nil {
					log.Printf("loki-arb: Polymarket subscription error: %v", err)
				}
			}
		}()
	}

	if kalshiClient != nil && len(kalshiMarkets) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			log.Printf("loki-arb: starting Kalshi subscription for %d markets", len(kalshiMarkets))
			if err := kalshiClient.Subscribe(ctx, kalshiMarkets, tickChan); err != nil {
				if ctx.Err() == nil {
					log.Printf("loki-arb: Kalshi subscription error: %v", err)
				}
			}
		}()
	}

	// Start strategies
	wg.Add(1)
	go func() {
		defer wg.Done()
		log.Printf("loki-arb: starting %s strategy", dutchBook.Name())
		dutchBook.Run(ctx, dutchBookChan, oppChan)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		log.Printf("loki-arb: starting %s strategy", crossVenue.Name())
		crossVenue.Run(ctx, crossVenueChan, oppChan)
	}()

	// Start opportunity processor
	wg.Add(1)
	go func() {
		defer wg.Done()
		log.Printf("loki-arb: starting opportunity processor")
		for {
			select {
			case <-ctx.Done():
				return
			case opp, ok := <-oppChan:
				if !ok {
					return
				}
				log.Printf("loki-arb: opportunity detected: %s", opp.String())
				exec := execManager.Execute(ctx, opp)
				if exec.Status == "rejected" {
					log.Printf("loki-arb: execution rejected: %s", exec.Error)
				} else {
					log.Printf("loki-arb: execution submitted: %s (status: %s)", exec.ID, exec.Status)
				}
			}
		}
	}()

	// Handle graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	log.Printf("loki-arb: arbitrage engine running, press Ctrl+C to stop")

	// Wait for shutdown signal
	sig := <-sigChan
	log.Printf("loki-arb: received signal %v, shutting down gracefully...", sig)

	// Cancel context to stop all goroutines
	cancel()

	// Close tickChan to signal shutdown to fan-out
	close(tickChan)

	// Close oppChan after fan-out is done
	go func() {
		// Wait a bit for strategies to finish
		wg.Wait()
	}()

	// Wait for all goroutines to finish
	wg.Wait()
	close(oppChan)

	log.Printf("loki-arb: shutdown complete")
}
