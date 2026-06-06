package main

import (
	"context"
	"log"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"net/http"

	"btc-paper-simulator/internal/api"
	"btc-paper-simulator/internal/config"
	"btc-paper-simulator/internal/httpclient"
	"btc-paper-simulator/internal/marketdata"
	"btc-paper-simulator/internal/simulator"
	"btc-paper-simulator/internal/storage"
)

func main() {
	cfg := config.Load()
	directClient := httpclient.NewDirect(8 * time.Second)

	proxyPool := httpclient.ParseProxyList(cfg.HTTPSProxyURL, cfg.HTTPSProxies)
	selectedProxy := strings.TrimSpace(cfg.HTTPSProxyURL)
	if len(proxyPool) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		picked, err := httpclient.SelectWorkingHTTPSProxy(ctx, proxyPool, cfg.ProxyPreferCountry, cfg.NoProxy)
		cancel()
		if err != nil {
			log.Printf("polymarket proxy probe failed, using configured HTTPS_PROXY: %v", err)
		} else if picked != "" {
			selectedProxy = picked
			log.Printf("polymarket outbound requests will use proxy %s", selectedProxy)
		}
	}

	polymarketClient := httpclient.NewHTTPSProxy(
		8*time.Second,
		selectedProxy,
		cfg.HTTPProxyURL,
		cfg.NoProxy,
	)

	store, err := storage.New(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("failed to init storage: %v", err)
	}
	defer store.Close()

	hub := api.NewHub()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var provider marketdata.Provider
	marketSource := strings.ToLower(strings.TrimSpace(cfg.MarketSource))
	switch marketSource {
	case "simulated":
		provider = marketdata.SimulatedProvider{Interval: time.Duration(cfg.TickInterval) * time.Second, StartAt: 60000}
	case "binance":
		provider = buildBinanceProvider(cfg, false, directClient, polymarketClient)
	case "polymarket":
		provider = buildBinanceProvider(cfg, true, directClient, polymarketClient)
	default:
		if cfg.UseBinance {
			provider = buildBinanceProvider(cfg, cfg.PolymarketRoundSync, directClient, polymarketClient)
		} else {
			provider = marketdata.SimulatedProvider{Interval: time.Duration(cfg.TickInterval) * time.Second, StartAt: 60000}
		}
	}

	engine := &simulator.Engine{
		Store:        store,
		Provider:     provider,
		Broadcaster:  hub,
		StartBalance: cfg.StartBalance,
		PaperPolymarket: simulator.PaperPolymarketConfig{
			Enabled:     cfg.PaperPolymarketEnabled,
			BaseURL:     cfg.PolymarketBaseURL,
			SeriesSlug:  cfg.PolymarketSeriesSlug,
			SlugPattern: cfg.PolymarketSlugPattern,
			SlippageBps: cfg.PaperPolymarketSlippageBps,
			FeeBps:      cfg.PaperPolymarketFeeBps,
			Client:      polymarketClient,
		},
		LiveTrading: simulator.LiveTradingConfig{
			Enabled:         cfg.LiveTradingEnabled,
			Mode:            cfg.LiveTradingMode,
			ExecutorURL:     cfg.LiveTradingExecutorURL,
			ExecutorSecret:  cfg.LiveTradingExecutorSecret,
			OrderType:       cfg.LiveTradingOrderType,
			MinConfidence:   cfg.LiveTradingMinConfidence,
			MaxAmount:       cfg.LiveTradingMaxAmount,
			MaxPrice:        cfg.LiveTradingMaxPrice,
			MinRoundSeconds: cfg.LiveTradingMinRoundSeconds,
			Timeout:         time.Duration(cfg.LiveTradingTimeoutSeconds) * time.Second,
			Client:          directClient,
		},
		AutoLearn: simulator.AutoLearnConfig{
			Enabled:            cfg.AutoLearnEnabled,
			Window:             cfg.AutoLearnWindow,
			MinTrades:          cfg.AutoLearnMinTrades,
			CooldownResolved:   cfg.AutoLearnCooldownResolved,
			WinRateLow:         cfg.AutoLearnWinRateLow,
			WinRateHigh:        cfg.AutoLearnWinRateHigh,
			StepUp:             cfg.AutoLearnStepUp,
			StepDown:           cfg.AutoLearnStepDown,
			MinConfidenceFloor: cfg.AutoLearnMinConfidenceFloor,
			MaxConfidenceCeil:  cfg.AutoLearnMaxConfidenceCeil,
			LossStreakTrigger:  cfg.AutoLearnLossStreakTrigger,
		},
	}
	go engine.Start(ctx)

	server := api.NewServer(store, hub, cfg.StartBalance, api.MarketReferenceConfig{
		Enabled:          strings.EqualFold(strings.TrimSpace(cfg.MarketSource), "polymarket") || cfg.PolymarketRoundSync,
		PolymarketURL:    cfg.PolymarketBaseURL,
		PolymarketSeries: cfg.PolymarketSeriesSlug,
		PolymarketSlug:   cfg.PolymarketSlugPattern,
		Client:           polymarketClient,
	}, api.ExecutionModePolicy{
		WebhookAllowed:    cfg.LiveTradingDashboardWebhook,
		WebhookConfigured: strings.TrimSpace(cfg.LiveTradingExecutorURL) != "",
	})
	router := server.Router()

	log.Printf("btc-paper-simulator api listening on :%s", cfg.Port)
	if err := router.Run(":" + cfg.Port); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func buildBinanceProvider(cfg config.AppConfig, forcePolymarketRounds bool, binanceClient, polymarketClient *http.Client) marketdata.Provider {
	usePolymarketRounds := forcePolymarketRounds || cfg.PolymarketRoundSync

	provider := marketdata.BinanceProvider{
		Interval: time.Duration(cfg.TickInterval) * time.Second,
		Client:   binanceClient,
	}
	if usePolymarketRounds {
		provider.SourceLabel = "binance_polymarket_rounds"
		provider.RoundResolver = &marketdata.PolymarketRoundResolver{
			BaseURL:     cfg.PolymarketBaseURL,
			SeriesSlug:  cfg.PolymarketSeriesSlug,
			SlugPattern: cfg.PolymarketSlugPattern,
			Client:      polymarketClient,
		}
	}
	return provider
}

