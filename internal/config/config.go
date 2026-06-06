package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type AppConfig struct {
	Port                        string
	DatabasePath                string
	UseBinance                  bool
	MarketSource                string
	PolymarketRoundSync         bool
	PolymarketBaseURL           string
	PolymarketSeriesSlug        string
	PolymarketSlugPattern       string
	PaperPolymarketEnabled      bool
	PaperPolymarketSlippageBps  float64
	PaperPolymarketFeeBps       float64
	TickInterval                int
	VirtualAmount               float64
	MinConfidence               float64
	StartBalance                float64
	AutoLearnEnabled            bool
	AutoLearnWindow             int
	AutoLearnMinTrades          int
	AutoLearnCooldownResolved   int
	AutoLearnWinRateLow         float64
	AutoLearnWinRateHigh        float64
	AutoLearnStepUp             float64
	AutoLearnStepDown           float64
	AutoLearnMinConfidenceFloor float64
	AutoLearnMaxConfidenceCeil  float64
	AutoLearnLossStreakTrigger  int
	LiveTradingEnabled          bool
	LiveTradingMode             string
	LiveTradingExecutorURL      string
	LiveTradingExecutorSecret   string
	LiveTradingOrderType        string
	LiveTradingMinConfidence    float64
	LiveTradingMaxAmount        float64
	LiveTradingMaxPrice         float64
	LiveTradingMinRoundSeconds  int
	LiveTradingTimeoutSeconds   int
	LiveTradingDashboardWebhook bool
	HTTPProxyURL                string
	HTTPSProxyURL               string
	HTTPSProxies                string
	ProxyPreferCountry          string
	NoProxy                     string
}

func Load() AppConfig {
	_ = godotenv.Load()

	return AppConfig{
		Port:                        getEnv("PORT", "8080"),
		DatabasePath:                getEnv("SQLITE_PATH", "./simulator.db"),
		UseBinance:                  getEnvBool("USE_BINANCE", false),
		MarketSource:                getEnv("MARKET_SOURCE", ""),
		PolymarketRoundSync:         getEnvBool("POLYMARKET_ROUND_SYNC", false),
		PolymarketBaseURL:           getEnv("POLYMARKET_BASE_URL", "https://gamma-api.polymarket.com"),
		PolymarketSeriesSlug:        getEnv("POLYMARKET_SERIES_SLUG", "btc-up-or-down-5m"),
		PolymarketSlugPattern:       getEnv("POLYMARKET_SLUG_PATTERN", "btc-updown-5m-%d"),
		PaperPolymarketEnabled:      getEnvBool("PAPER_POLYMARKET_ENABLED", true),
		PaperPolymarketSlippageBps:  getEnvFloat("PAPER_POLYMARKET_SLIPPAGE_BPS", 1),
		PaperPolymarketFeeBps:       getEnvFloat("PAPER_POLYMARKET_FEE_BPS", 0),
		TickInterval:                getEnvInt("TICK_INTERVAL_SECONDS", 5),
		VirtualAmount:               getEnvFloat("VIRTUAL_AMOUNT", 10),
		MinConfidence:               getEnvFloat("MIN_CONFIDENCE", 0.4),
		StartBalance:                getEnvFloat("START_BALANCE", 0),
		AutoLearnEnabled:            getEnvBool("AUTO_LEARN_ENABLED", true),
		AutoLearnWindow:             getEnvInt("AUTO_LEARN_WINDOW", 30),
		AutoLearnMinTrades:          getEnvInt("AUTO_LEARN_MIN_TRADES", 12),
		AutoLearnCooldownResolved:   getEnvInt("AUTO_LEARN_COOLDOWN_RESOLVED", 5),
		AutoLearnWinRateLow:         getEnvFloat("AUTO_LEARN_WINRATE_LOW", 0.45),
		AutoLearnWinRateHigh:        getEnvFloat("AUTO_LEARN_WINRATE_HIGH", 0.6),
		AutoLearnStepUp:             getEnvFloat("AUTO_LEARN_STEP_UP", 0.03),
		AutoLearnStepDown:           getEnvFloat("AUTO_LEARN_STEP_DOWN", 0.02),
		AutoLearnMinConfidenceFloor: getEnvFloat("AUTO_LEARN_MIN_CONFIDENCE_FLOOR", 0.2),
		AutoLearnMaxConfidenceCeil:  getEnvFloat("AUTO_LEARN_MAX_CONFIDENCE_CEIL", 0.75),
		AutoLearnLossStreakTrigger:  getEnvInt("AUTO_LEARN_LOSS_STREAK_TRIGGER", 3),
		LiveTradingEnabled:          getEnvBool("LIVE_TRADING_ENABLED", false),
		LiveTradingMode:             getEnv("LIVE_TRADING_MODE", "disabled"),
		LiveTradingExecutorURL:      getEnv("LIVE_TRADING_EXECUTOR_URL", ""),
		LiveTradingExecutorSecret:   getEnv("LIVE_TRADING_EXECUTOR_SECRET", ""),
		LiveTradingOrderType:        getEnv("LIVE_TRADING_ORDER_TYPE", "FOK"),
		LiveTradingMinConfidence:    getEnvFloat("LIVE_TRADING_MIN_CONFIDENCE", 0.65),
		LiveTradingMaxAmount:        getEnvFloat("LIVE_TRADING_MAX_AMOUNT", 1),
		LiveTradingMaxPrice:         getEnvFloat("LIVE_TRADING_MAX_PRICE", 0.99),
		LiveTradingMinRoundSeconds:  getEnvInt("LIVE_TRADING_MIN_ROUND_SECONDS", 30),
		LiveTradingTimeoutSeconds:   getEnvInt("LIVE_TRADING_TIMEOUT_SECONDS", 4),
		LiveTradingDashboardWebhook: getEnvBool("LIVE_TRADING_DASHBOARD_WEBHOOK_ENABLED", false),
		HTTPProxyURL:                getEnv("HTTP_PROXY", ""),
		HTTPSProxyURL:               getEnv("HTTPS_PROXY", ""),
		HTTPSProxies:                getEnv("HTTPS_PROXIES", ""),
		ProxyPreferCountry:          getEnv("PROXY_PREFER_COUNTRY", "AT"),
		NoProxy:                     getEnv("NO_PROXY", ""),
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvFloat(key string, fallback float64) float64 {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvBool(key string, fallback bool) bool {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}
