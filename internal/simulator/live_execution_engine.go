package simulator

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"btc-paper-simulator/internal/rounds"
	"btc-paper-simulator/internal/storage"
)

func (e *Engine) executeLiveTrade(ctx context.Context, round *rounds.Round, prediction storage.Prediction, entry PaperPolymarketEntry) {
	e.executeLiveTradeForSource(ctx, round, prediction, entry, "active", "active", nil)
}

func (e *Engine) executeShadowLiveTrade(ctx context.Context, round *rounds.Round, parentPrediction storage.Prediction, experiment storage.StrategyExperiment, entry PaperPolymarketEntry) {
	experimentID := experiment.ID
	prediction := storage.Prediction{
		ID:         parentPrediction.ID,
		RoundID:    experiment.RoundID,
		Prediction: experiment.Prediction,
		Confidence: experiment.Confidence,
		Score:      experiment.Score,
		Reason:     experiment.Reason,
	}
	e.executeLiveTradeForSource(ctx, round, prediction, entry, "shadow", experiment.StrategyName, &experimentID)
}

func (e *Engine) executeLiveTradeForSource(ctx context.Context, round *rounds.Round, prediction storage.Prediction, entry PaperPolymarketEntry, source string, strategyName string, experimentID *int64) {
	liveCfg := e.effectiveLiveTradingConfig(ctx)
	if !liveCfg.Enabled {
		return
	}

	now := time.Now().UTC()
	plan := PlanLiveTrade(liveCfg, round, prediction, entry, now)
	record := storage.TradeExecution{
		PredictionID: prediction.ID,
		ExperimentID: experimentID,
		RoundID:      prediction.RoundID,
		CreatedAt:    now,
		Source:       source,
		StrategyName: strategyName,
		Mode:         normalizeLiveTradingMode(liveCfg),
		Status:       plan.Status,
		MarketSlug:   entry.MarketSlug,
		TokenID:      strings.TrimSpace(entryTokenID(entry, prediction.Prediction)),
		Prediction:   prediction.Prediction,
		Side:         "BUY",
		OrderType:    normalizedOrderType(liveCfg.OrderType),
		Amount:       derefFloat(entry.Cost),
		MaxPrice:     plan.MaxPrice,
		Confidence:   prediction.Confidence,
		Reason:       plan.Reason,
	}

	if plan.Request != nil {
		record.TokenID = plan.Request.TokenID
		record.Side = plan.Request.Side
		record.OrderType = plan.Request.OrderType
		record.Amount = plan.Request.Amount
		record.MaxPrice = &plan.Request.MaxPrice
		plan.Request.Source = source
		plan.Request.StrategyName = strategyName
		plan.Request.ExperimentID = experimentID

		response, requestJSON, err := ExecuteLiveTrade(ctx, liveCfg, *plan.Request)
		record.RequestJSON = requestJSON
		if responseJSON, marshalErr := json.Marshal(response); marshalErr == nil {
			record.ResponseJSON = string(responseJSON)
		}
		record.Status = response.Status
		if record.Status == "" {
			record.Status = "submitted"
		}
		if err != nil {
			record.Status = "error"
			record.Error = err.Error()
		}
		if response.ErrorMessage != "" {
			record.Error = response.ErrorMessage
		}
	}

	created, err := e.Store.CreateTradeExecution(ctx, record)
	if err != nil {
		log.Printf("simulator: create trade execution failed: %v", err)
		return
	}
	e.Broadcast("trade_execution_created", created)
}

func (e *Engine) effectiveLiveTradingConfig(ctx context.Context) LiveTradingConfig {
	cfg := e.LiveTrading
	settings, err := e.Store.GetExecutionSettings(ctx)
	if err != nil {
		log.Printf("simulator: get execution settings failed: %v", err)
		return cfg
	}
	cfg.Mode = settings.Mode
	cfg.Enabled = settings.Mode != "disabled"
	return cfg
}

func normalizedOrderType(value string) string {
	orderType := strings.ToUpper(strings.TrimSpace(value))
	if orderType == "" {
		return "FOK"
	}
	return orderType
}

func derefFloat(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}
