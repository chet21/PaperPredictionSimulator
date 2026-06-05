package simulator

import (
	"context"
	"log"
	"time"

	"btc-paper-simulator/internal/analytics"
	"btc-paper-simulator/internal/marketdata"
	"btc-paper-simulator/internal/rounds"
	"btc-paper-simulator/internal/storage"
	"btc-paper-simulator/internal/strategy"
)

type Broadcaster interface {
	Broadcast(event string, payload any)
}

type Engine struct {
	Store           *storage.Store
	Provider        marketdata.Provider
	Broadcaster     Broadcaster
	StartBalance    float64
	AutoLearn       AutoLearnConfig
	PaperPolymarket PaperPolymarketConfig
	LiveTrading     LiveTradingConfig

	lastAutoLearnResolvedCount int
}

func (e *Engine) Start(ctx context.Context) {
	out := make(chan marketdata.PriceTick, 256)
	go e.Provider.Start(ctx, out)

	for {
		select {
		case <-ctx.Done():
			return
		case tick := <-out:
			e.handleTick(ctx, tick)
		}
	}
}

func (e *Engine) handleTick(ctx context.Context, tick marketdata.PriceTick) {
	if err := e.Store.InsertTick(ctx, tick); err != nil {
		log.Printf("simulator: insert tick failed: %v", err)
		return
	}
	e.Broadcast("price_tick", tick)

	currentRound, err := e.Store.GetCurrentRound(ctx)
	if err != nil {
		log.Printf("simulator: get current round failed: %v", err)
		return
	}
	start, end := rounds.RoundWindow(tick.Timestamp)
	if resolver, ok := e.Provider.(marketdata.RoundWindowResolver); ok {
		if resolvedStart, resolvedEnd, resolved := resolver.ResolveRoundWindow(tick.Timestamp); resolved {
			start = resolvedStart
			end = resolvedEnd
		}
	}

	if currentRound == nil {
		currentRound, err = e.Store.CreateRound(ctx, start, end, tick.Price)
		if err != nil {
			log.Printf("simulator: create round failed: %v", err)
			return
		}
		e.createPrediction(ctx, currentRound)
		e.Broadcast("round_started", currentRound)
		return
	}

	if !tick.Timestamp.Before(currentRound.EndTime) {
		closedRound, err := e.Store.CloseRound(ctx, currentRound.ID, tick.Price)
		if err != nil {
			log.Printf("simulator: close round failed: %v", err)
			return
		}
		e.settlePrediction(ctx, closedRound)
		e.Broadcast("round_closed", closedRound)

		newRound, err := e.Store.CreateRound(ctx, start, end, tick.Price)
		if err != nil {
			log.Printf("simulator: create new round failed: %v", err)
			return
		}
		e.createPrediction(ctx, newRound)
		e.Broadcast("round_started", newRound)
		return
	}

	if err := e.Store.UpdateRoundClosePrice(ctx, currentRound.ID, tick.Price); err != nil {
		log.Printf("simulator: update current round close price failed: %v", err)
	}
	e.fillPendingTargetEntries(ctx, currentRound)
}

func (e *Engine) createPrediction(ctx context.Context, round *rounds.Round) {
	if round == nil {
		return
	}
	cfg, err := e.Store.GetStrategyConfig(ctx)
	if err != nil {
		log.Printf("simulator: get strategy config failed: %v", err)
		return
	}

	ticks, err := e.Store.GetTicksSince(ctx, round.StartTime.Add(-10*time.Minute), 2000)
	if err != nil {
		log.Printf("simulator: get ticks for prediction failed: %v", err)
		return
	}

	strategyEngine := strategy.V1{Config: cfg}
	decision := strategyEngine.Decide(round.StartTime, ticks)
	paperEntry := CreatePaperPolymarketEntry(
		ctx,
		e.PaperPolymarket,
		round,
		decision.Prediction,
		cfg.PaperEntryAmount,
		cfg.PaperWaitForTargetCoefficient,
		cfg.PaperTargetCoefficient,
		cfg.PaperTrailAfterTarget,
		cfg.PaperTrailingReversalPct,
		0,
	)
	prediction, err := e.Store.CreatePrediction(ctx, storage.Prediction{
		RoundID:                  round.ID,
		CreatedAt:                time.Now().UTC(),
		Prediction:               decision.Prediction,
		Confidence:               decision.Confidence,
		Score:                    decision.Score,
		VirtualAmount:            cfg.VirtualAmount,
		PnL:                      0,
		FeaturesJSON:             decision.FeaturesJSON,
		Reason:                   decision.Reason,
		PaperMarketSlug:          paperEntry.MarketSlug,
		PaperFillStatus:          paperEntry.Status,
		PaperEntryPrice:          paperEntry.EntryPrice,
		PaperEffectiveEntryPrice: paperEntry.EffectivePrice,
		PaperShares:              paperEntry.Shares,
		PaperCost:                paperEntry.Cost,
		PaperReason:              paperEntry.Reason,
	})
	if err == nil {
		e.Broadcast("prediction_created", prediction)
		e.executeLiveTrade(ctx, round, *prediction, paperEntry)
	} else {
		log.Printf("simulator: create prediction failed: %v", err)
	}

	for _, rule := range strategy.ExperimentRules() {
		experimentDecision := strategyEngine.DecideWithRule(round.StartTime, ticks, rule)
		paperEntry := PaperPolymarketEntry{Status: "disabled", Reason: "shadow_entry_disabled"}
		shadowLiveEnabled := strategy.ShadowTradeEnabled(cfg, rule.Name)
		if strategy.ShadowEntryEnabled(cfg, rule.Name) || shadowLiveEnabled {
			paperEntry = CreatePaperPolymarketEntry(
				ctx,
				e.PaperPolymarket,
				round,
				experimentDecision.Prediction,
				cfg.PaperEntryAmount,
				cfg.PaperWaitForTargetCoefficient,
				cfg.PaperTargetCoefficient,
				cfg.PaperTrailAfterTarget,
				cfg.PaperTrailingReversalPct,
				0,
			)
		}
		experiment, err := e.Store.CreateStrategyExperiment(ctx, storage.StrategyExperiment{
			RoundID:                  round.ID,
			CreatedAt:                time.Now().UTC(),
			StrategyName:             rule.Name,
			Prediction:               experimentDecision.Prediction,
			Confidence:               experimentDecision.Confidence,
			Score:                    experimentDecision.Score,
			FeaturesJSON:             experimentDecision.FeaturesJSON,
			Reason:                   experimentDecision.Reason,
			PnL:                      0,
			PaperMarketSlug:          paperEntry.MarketSlug,
			PaperFillStatus:          paperEntry.Status,
			PaperEntryPrice:          paperEntry.EntryPrice,
			PaperEffectiveEntryPrice: paperEntry.EffectivePrice,
			PaperShares:              paperEntry.Shares,
			PaperCost:                paperEntry.Cost,
			PaperReason:              paperEntry.Reason,
		})
		if err != nil {
			log.Printf("simulator: create strategy experiment failed (%s): %v", rule.Name, err)
			continue
		}
		if shadowLiveEnabled && prediction != nil {
			e.executeShadowLiveTrade(ctx, round, *prediction, *experiment, paperEntry)
		}
	}
}

func (e *Engine) fillPendingTargetEntries(ctx context.Context, round *rounds.Round) {
	if round == nil {
		return
	}
	cfg, err := e.Store.GetStrategyConfig(ctx)
	if err != nil {
		log.Printf("simulator: get strategy config for pending paper entries failed: %v", err)
		return
	}
	if !cfg.PaperWaitForTargetCoefficient {
		return
	}

	prediction, err := e.Store.GetPredictionByRoundID(ctx, round.ID)
	if err == nil && prediction != nil && isPendingPaperTargetStatus(prediction.PaperFillStatus) {
		entry := CreatePaperPolymarketEntry(
			ctx,
			e.PaperPolymarket,
			round,
			prediction.Prediction,
			cfg.PaperEntryAmount,
			cfg.PaperWaitForTargetCoefficient,
			cfg.PaperTargetCoefficient,
			cfg.PaperTrailAfterTarget,
			cfg.PaperTrailingReversalPct,
			bestCoefficientFromReason(prediction.PaperReason),
		)
		if shouldUpdatePendingPaperEntry(entry.Status) {
			if err := e.Store.UpdatePredictionPaperEntry(ctx, prediction.ID, storage.Prediction{
				PaperMarketSlug:          entry.MarketSlug,
				PaperFillStatus:          entry.Status,
				PaperEntryPrice:          entry.EntryPrice,
				PaperEffectiveEntryPrice: entry.EffectivePrice,
				PaperShares:              entry.Shares,
				PaperCost:                entry.Cost,
				PaperReason:              entry.Reason,
			}); err != nil {
				log.Printf("simulator: fill pending prediction paper entry failed: %v", err)
			} else {
				e.Broadcast("prediction_created", entry)
				e.executeLiveTrade(ctx, round, *prediction, entry)
			}
		}
	}

	experiments, err := e.Store.ListStrategyExperimentsByRound(ctx, round.ID)
	if err != nil {
		log.Printf("simulator: list experiments for pending paper entries failed: %v", err)
		return
	}
	for _, experiment := range experiments {
		if !isPendingPaperTargetStatus(experiment.PaperFillStatus) {
			continue
		}
		entry := CreatePaperPolymarketEntry(
			ctx,
			e.PaperPolymarket,
			round,
			experiment.Prediction,
			cfg.PaperEntryAmount,
			cfg.PaperWaitForTargetCoefficient,
			cfg.PaperTargetCoefficient,
			cfg.PaperTrailAfterTarget,
			cfg.PaperTrailingReversalPct,
			bestCoefficientFromReason(experiment.PaperReason),
		)
		if !shouldUpdatePendingPaperEntry(entry.Status) {
			continue
		}
		updatedExperiment := experiment
		updatedExperiment.PaperMarketSlug = entry.MarketSlug
		updatedExperiment.PaperFillStatus = entry.Status
		updatedExperiment.PaperEntryPrice = entry.EntryPrice
		updatedExperiment.PaperEffectiveEntryPrice = entry.EffectivePrice
		updatedExperiment.PaperShares = entry.Shares
		updatedExperiment.PaperCost = entry.Cost
		updatedExperiment.PaperReason = entry.Reason
		if err := e.Store.UpdateStrategyExperimentPaperEntry(ctx, experiment.ID, storage.StrategyExperiment{
			PaperMarketSlug:          entry.MarketSlug,
			PaperFillStatus:          entry.Status,
			PaperEntryPrice:          entry.EntryPrice,
			PaperEffectiveEntryPrice: entry.EffectivePrice,
			PaperShares:              entry.Shares,
			PaperCost:                entry.Cost,
			PaperReason:              entry.Reason,
		}); err != nil {
			log.Printf("simulator: fill pending experiment paper entry failed: %v", err)
		} else {
			e.Broadcast("analytics_updated", nil)
			if strategy.ShadowTradeEnabled(cfg, experiment.StrategyName) && prediction != nil {
				e.executeShadowLiveTrade(ctx, round, *prediction, updatedExperiment, entry)
			}
		}
	}
}

func isPendingPaperTargetStatus(status string) bool {
	return status == "waiting_target" || status == "trailing_target"
}

func shouldUpdatePendingPaperEntry(status string) bool {
	return status == "filled" || status == "waiting_target" || status == "trailing_target"
}

func (e *Engine) settlePrediction(ctx context.Context, closedRound *rounds.Round) {
	if closedRound == nil {
		return
	}
	prediction, err := e.Store.GetPredictionByRoundID(ctx, closedRound.ID)
	if err != nil || prediction == nil {
		return
	}

	pnl, wasCorrect := CalculatePnL(prediction.Prediction, closedRound.Result, prediction.VirtualAmount)
	if err := e.Store.ResolvePrediction(ctx, prediction.ID, pnl, wasCorrect); err != nil {
		log.Printf("simulator: resolve prediction failed: %v", err)
	}
	paperPayout, paperPnL := ResolvePaperPolymarketPnL(prediction.Prediction, closedRound.Result, prediction.PaperShares, prediction.PaperCost)
	if paperPayout != nil || paperPnL != nil {
		if err := e.Store.ResolvePredictionPaper(ctx, prediction.ID, paperPayout, paperPnL); err != nil {
			log.Printf("simulator: resolve paper prediction failed: %v", err)
		}
	}

	experiments, err := e.Store.ListStrategyExperimentsByRound(ctx, closedRound.ID)
	if err == nil {
		for _, experiment := range experiments {
			experimentPnL, experimentCorrect := CalculatePnL(experiment.Prediction, closedRound.Result, prediction.VirtualAmount)
			if err := e.Store.ResolveStrategyExperiment(ctx, experiment.ID, closedRound.Result, experimentPnL, experimentCorrect); err != nil {
				log.Printf("simulator: resolve strategy experiment failed: %v", err)
			}
			paperPayout, paperPnL := ResolvePaperPolymarketPnL(experiment.Prediction, closedRound.Result, experiment.PaperShares, experiment.PaperCost)
			if paperPayout != nil || paperPnL != nil {
				if err := e.Store.ResolveStrategyExperimentPaper(ctx, experiment.ID, paperPayout, paperPnL); err != nil {
					log.Printf("simulator: resolve strategy experiment paper failed: %v", err)
				}
			}
		}
	} else {
		log.Printf("simulator: list strategy experiments by round failed: %v", err)
	}

	if wasCorrect != nil && !*wasCorrect && prediction.Prediction != strategy.DirectionSKIP {
		category, notes := analytics.ClassifyMistake(*prediction, closedRound.Result)
		if _, err := e.Store.CreateMistakeReview(ctx, storage.MistakeReview{
			PredictionID: prediction.ID,
			RoundID:      closedRound.ID,
			Category:     category,
			Notes:        notes,
			CreatedAt:    time.Now().UTC(),
		}); err != nil {
			log.Printf("simulator: create mistake review failed: %v", err)
		}
	}

	resolved, err := e.Store.ListResolvedPredictions(ctx)
	if err != nil {
		return
	}
	summary := analytics.BuildSummary(resolved, e.StartBalance)
	e.Broadcast("analytics_updated", summary)
	e.applyAutoLearning(ctx, resolved)
}

func (e *Engine) Broadcast(event string, payload any) {
	if e.Broadcaster != nil {
		e.Broadcaster.Broadcast(event, payload)
	}
}
