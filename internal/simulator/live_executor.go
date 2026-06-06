package simulator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"btc-paper-simulator/internal/rounds"
	"btc-paper-simulator/internal/storage"
	"btc-paper-simulator/internal/strategy"
)

type LiveTradingConfig struct {
	Enabled         bool
	Mode            string
	ExecutorURL     string
	ExecutorSecret  string
	OrderType       string
	MinConfidence   float64
	MaxAmount       float64
	MaxPrice        float64
	MinRoundSeconds int
	Timeout         time.Duration
	Client          *http.Client
}

type LiveTradeRequest struct {
	PredictionID int64              `json:"prediction_id"`
	ExperimentID *int64             `json:"experiment_id,omitempty"`
	RoundID      int64              `json:"round_id"`
	Source       string             `json:"source"`
	StrategyName string             `json:"strategy_name"`
	MarketSlug   string             `json:"market_slug"`
	TokenID      string             `json:"token_id"`
	Prediction   strategy.Direction `json:"prediction"`
	Side         string             `json:"side"`
	OrderType    string             `json:"order_type"`
	Amount       float64            `json:"amount"`
	MaxPrice     float64            `json:"max_price"`
	Confidence   float64            `json:"confidence"`
	RoundStart   time.Time          `json:"round_start"`
	RoundEnd     time.Time          `json:"round_end"`
	Reason       string             `json:"reason"`
}

type LiveTradeResponse struct {
	Status       string   `json:"status"`
	OrderID      string   `json:"order_id,omitempty"`
	ErrorMessage string   `json:"error_message,omitempty"`
	FillPrice    *float64 `json:"fill_price,omitempty"`
	FilledAmount *float64 `json:"filled_amount,omitempty"`
	Raw          any      `json:"raw,omitempty"`
}

type liveTradePlan struct {
	Status   string
	Reason   string
	Request  *LiveTradeRequest
	MaxPrice *float64
}

func PlanLiveTrade(
	cfg LiveTradingConfig,
	round *rounds.Round,
	prediction storage.Prediction,
	entry PaperPolymarketEntry,
	now time.Time,
) liveTradePlan {
	mode := normalizeLiveTradingMode(cfg)
	if !cfg.Enabled || mode == "disabled" {
		return liveTradePlan{Status: "disabled", Reason: "live_trading_disabled"}
	}
	if prediction.Prediction == strategy.DirectionSKIP {
		return liveTradePlan{Status: "skipped", Reason: "prediction_skip"}
	}
	if entry.Status != "filled" {
		return liveTradePlan{Status: "blocked", Reason: fmt.Sprintf("paper_entry_not_filled:%s", entry.Status)}
	}
	if prediction.Confidence < cfg.MinConfidence {
		return liveTradePlan{Status: "blocked", Reason: "confidence_below_live_threshold"}
	}
	if round == nil {
		return liveTradePlan{Status: "blocked", Reason: "missing_round"}
	}
	if remaining := round.EndTime.Sub(now.UTC()); remaining < time.Duration(cfg.MinRoundSeconds)*time.Second {
		return liveTradePlan{Status: "blocked", Reason: "round_too_close_to_end"}
	}
	if entry.Cost == nil || *entry.Cost <= 0 {
		return liveTradePlan{Status: "blocked", Reason: "missing_or_invalid_entry_amount"}
	}
	if cfg.MaxAmount <= 0 {
		return liveTradePlan{Status: "blocked", Reason: "invalid_live_max_amount"}
	}
	amount := *entry.Cost
	if amount > cfg.MaxAmount {
		return liveTradePlan{Status: "blocked", Reason: "entry_amount_exceeds_live_max"}
	}
	if entry.EffectivePrice == nil || *entry.EffectivePrice <= 0 || *entry.EffectivePrice >= 1 {
		return liveTradePlan{Status: "blocked", Reason: "missing_or_invalid_max_price"}
	}
	maxPrice := *entry.EffectivePrice
	if cfg.MaxPrice > 0 && maxPrice > cfg.MaxPrice {
		return liveTradePlan{Status: "blocked", Reason: "max_price_exceeds_live_limit", MaxPrice: &maxPrice}
	}

	tokenID := strings.TrimSpace(entryTokenID(entry, prediction.Prediction))
	if tokenID == "" {
		return liveTradePlan{Status: "blocked", Reason: "missing_outcome_token_id", MaxPrice: &maxPrice}
	}

	orderType := strings.ToUpper(strings.TrimSpace(cfg.OrderType))
	if orderType == "" {
		orderType = "FOK"
	}

	request := LiveTradeRequest{
		PredictionID: prediction.ID,
		RoundID:      prediction.RoundID,
		Source:       "active",
		StrategyName: "active",
		MarketSlug:   entry.MarketSlug,
		TokenID:      tokenID,
		Prediction:   prediction.Prediction,
		Side:         "BUY",
		OrderType:    orderType,
		Amount:       amount,
		MaxPrice:     maxPrice,
		Confidence:   prediction.Confidence,
		RoundStart:   round.StartTime,
		RoundEnd:     round.EndTime,
		Reason:       prediction.Reason,
	}
	return liveTradePlan{Status: "ready", Reason: "risk_checks_passed", Request: &request, MaxPrice: &maxPrice}
}

func ExecuteLiveTrade(ctx context.Context, cfg LiveTradingConfig, req LiveTradeRequest) (LiveTradeResponse, string, error) {
	mode := normalizeLiveTradingMode(cfg)
	body, err := json.Marshal(req)
	if err != nil {
		return LiveTradeResponse{Status: "error", ErrorMessage: err.Error()}, "", err
	}

	if mode == "dry_run" {
		return LiveTradeResponse{Status: "dry_run"}, string(body), nil
	}
	if mode != "webhook" {
		err := fmt.Errorf("unsupported live trading mode %q", mode)
		return LiveTradeResponse{Status: "error", ErrorMessage: err.Error()}, string(body), err
	}
	if strings.TrimSpace(cfg.ExecutorURL) == "" {
		err := fmt.Errorf("live trading webhook URL is empty")
		return LiveTradeResponse{Status: "error", ErrorMessage: err.Error()}, string(body), err
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 4 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, cfg.ExecutorURL, bytes.NewReader(body))
	if err != nil {
		return LiveTradeResponse{Status: "error", ErrorMessage: err.Error()}, string(body), err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if secret := strings.TrimSpace(cfg.ExecutorSecret); secret != "" {
		httpReq.Header.Set("X-Executor-Secret", secret)
	}

	client := cfg.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return LiveTradeResponse{Status: "error", ErrorMessage: err.Error()}, string(body), err
	}
	defer resp.Body.Close()

	var parsed LiveTradeResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return LiveTradeResponse{Status: "error", ErrorMessage: err.Error()}, string(body), err
	}
	if parsed.Status == "" {
		parsed.Status = "submitted"
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		err := fmt.Errorf("executor returned status %d", resp.StatusCode)
		if parsed.ErrorMessage == "" {
			parsed.ErrorMessage = err.Error()
		}
		return parsed, string(body), err
	}
	return parsed, string(body), nil
}

func normalizeLiveTradingMode(cfg LiveTradingConfig) string {
	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode == "" {
		if cfg.Enabled {
			return "dry_run"
		}
		return "disabled"
	}
	return mode
}

func entryTokenID(entry PaperPolymarketEntry, prediction strategy.Direction) string {
	if prediction == strategy.DirectionUP {
		return entry.UpTokenID
	}
	if prediction == strategy.DirectionDOWN {
		return entry.DownTokenID
	}
	return ""
}
