package simulator

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"btc-paper-simulator/internal/marketdata"
	"btc-paper-simulator/internal/rounds"
	"btc-paper-simulator/internal/strategy"
)

type PaperPolymarketConfig struct {
	Enabled     bool
	BaseURL     string
	SeriesSlug  string
	SlugPattern string
	SlippageBps float64
	FeeBps      float64
	Client      *http.Client
}

type PaperPolymarketEntry struct {
	Status         string
	MarketSlug     string
	UpTokenID      string
	DownTokenID    string
	EntryPrice     *float64
	EffectivePrice *float64
	Shares         *float64
	Cost           *float64
	Reason         string
}

func CreatePaperPolymarketEntry(
	ctx context.Context,
	cfg PaperPolymarketConfig,
	round *rounds.Round,
	prediction strategy.Direction,
	virtualAmount float64,
	waitForTargetCoefficient bool,
	targetCoefficient float64,
	trailAfterTarget bool,
	trailingReversalPct float64,
	previousBestCoefficient float64,
) PaperPolymarketEntry {
	if !cfg.Enabled {
		return PaperPolymarketEntry{Status: "disabled", Reason: "paper_polymarket_disabled"}
	}
	if prediction == strategy.DirectionSKIP {
		zero := 0.0
		return PaperPolymarketEntry{Status: "skipped", Cost: &zero, Reason: "prediction_skip"}
	}
	if virtualAmount <= 0 {
		return PaperPolymarketEntry{Status: "no_fill", Reason: "invalid_virtual_amount"}
	}

	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 4 * time.Second}
	}
	snapshot, err := marketdata.FetchPolymarketRoundSnapshot(reqCtx, client, cfg.BaseURL, cfg.SeriesSlug, cfg.SlugPattern, round.StartTime)
	if err != nil {
		return PaperPolymarketEntry{Status: "no_fill", Reason: fmt.Sprintf("snapshot_error=%v", err)}
	}

	var entryPrice *float64
	if prediction == strategy.DirectionUP {
		entryPrice = snapshot.UpPrice
	} else if prediction == strategy.DirectionDOWN {
		entryPrice = snapshot.DownPrice
	}
	if entryPrice == nil || *entryPrice <= 0 || *entryPrice >= 1 {
		return PaperPolymarketEntry{
			Status:      "no_fill",
			MarketSlug:  snapshot.RoundSlug,
			UpTokenID:   snapshot.UpTokenID,
			DownTokenID: snapshot.DownTokenID,
			Reason:      "missing_or_invalid_outcome_price",
		}
	}

	effectivePrice := clampFloat(*entryPrice*(1+cfg.SlippageBps/10000), 0.01, 0.99)
	currentCoefficient := coefficientFromPrice(effectivePrice)
	if waitForTargetCoefficient {
		if targetCoefficient <= 1 {
			return PaperPolymarketEntry{
				Status:         "no_fill",
				MarketSlug:     snapshot.RoundSlug,
				UpTokenID:      snapshot.UpTokenID,
				DownTokenID:    snapshot.DownTokenID,
				EntryPrice:     entryPrice,
				EffectivePrice: &effectivePrice,
				Reason:         "invalid_target_coefficient",
			}
		}
		if currentCoefficient < targetCoefficient {
			return PaperPolymarketEntry{
				Status:         "waiting_target",
				MarketSlug:     snapshot.RoundSlug,
				UpTokenID:      snapshot.UpTokenID,
				DownTokenID:    snapshot.DownTokenID,
				EntryPrice:     entryPrice,
				EffectivePrice: &effectivePrice,
				Reason: fmt.Sprintf(
					"waiting_target_coefficient; price_source=%s; target_coefficient=%.2f; current_coefficient=%.2f; max_entry_price=%.4f",
					snapshot.Source,
					targetCoefficient,
					currentCoefficient,
					targetPriceForCoefficient(targetCoefficient),
				),
			}
		}
		if trailAfterTarget {
			if trailingReversalPct <= 0 {
				trailingReversalPct = 3
			}
			bestCoefficient := currentCoefficient
			if previousBestCoefficient > bestCoefficient {
				bestCoefficient = previousBestCoefficient
			}
			entryTriggerCoefficient := bestCoefficient * (1 - trailingReversalPct/100)
			if previousBestCoefficient > 0 && currentCoefficient <= entryTriggerCoefficient {
				return createFilledPaperEntry(cfg, snapshot.RoundSlug, snapshot.UpTokenID, snapshot.DownTokenID, entryPrice, effectivePrice, virtualAmount, fmt.Sprintf(
					"paper_only; trailing_fill; price_source=%s; slippage_bps=%.2f; fee_bps=%.2f; target_coefficient=%.2f; best_coefficient=%.2f; current_coefficient=%.2f; reversal_pct=%.2f; entry_coefficient=%.2f",
					snapshot.Source,
					cfg.SlippageBps,
					cfg.FeeBps,
					targetCoefficient,
					bestCoefficient,
					currentCoefficient,
					trailingReversalPct,
					currentCoefficient,
				))
			}
			return PaperPolymarketEntry{
				Status:         "trailing_target",
				MarketSlug:     snapshot.RoundSlug,
				UpTokenID:      snapshot.UpTokenID,
				DownTokenID:    snapshot.DownTokenID,
				EntryPrice:     entryPrice,
				EffectivePrice: &effectivePrice,
				Reason: fmt.Sprintf(
					"trailing_target; price_source=%s; target_coefficient=%.2f; best_coefficient=%.2f; current_coefficient=%.2f; reversal_pct=%.2f; entry_trigger_coefficient=%.2f",
					snapshot.Source,
					targetCoefficient,
					bestCoefficient,
					currentCoefficient,
					trailingReversalPct,
					entryTriggerCoefficient,
				),
			}
		}
	}
	return createFilledPaperEntry(cfg, snapshot.RoundSlug, snapshot.UpTokenID, snapshot.DownTokenID, entryPrice, effectivePrice, virtualAmount, fmt.Sprintf(
		"paper_only; price_source=%s; slippage_bps=%.2f; fee_bps=%.2f; entry_coefficient=%.2f",
		snapshot.Source,
		cfg.SlippageBps,
		cfg.FeeBps,
		currentCoefficient,
	))
}

func createFilledPaperEntry(cfg PaperPolymarketConfig, marketSlug string, upTokenID string, downTokenID string, entryPrice *float64, effectivePrice float64, virtualAmount float64, reason string) PaperPolymarketEntry {
	fee := virtualAmount * cfg.FeeBps / 10000
	netSpend := virtualAmount - fee
	if netSpend <= 0 {
		return PaperPolymarketEntry{Status: "no_fill", MarketSlug: marketSlug, UpTokenID: upTokenID, DownTokenID: downTokenID, Reason: "fee_exceeds_virtual_amount"}
	}
	shares := netSpend / effectivePrice
	cost := virtualAmount

	return PaperPolymarketEntry{
		Status:         "filled",
		MarketSlug:     marketSlug,
		UpTokenID:      upTokenID,
		DownTokenID:    downTokenID,
		EntryPrice:     entryPrice,
		EffectivePrice: &effectivePrice,
		Shares:         &shares,
		Cost:           &cost,
		Reason:         reason,
	}
}

func ResolvePaperPolymarketPnL(prediction strategy.Direction, result rounds.Result, shares, cost *float64) (payout *float64, pnl *float64) {
	if prediction == strategy.DirectionSKIP {
		zero := 0.0
		return &zero, &zero
	}
	if shares == nil || cost == nil {
		return nil, nil
	}

	won := (prediction == strategy.DirectionUP && result == rounds.ResultUP) ||
		(prediction == strategy.DirectionDOWN && result == rounds.ResultDOWN)

	payoutValue := 0.0
	if won {
		payoutValue = *shares
	}
	pnlValue := payoutValue - *cost
	return &payoutValue, &pnlValue
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func coefficientFromPrice(price float64) float64 {
	if price <= 0 {
		return 0
	}
	return 1 / price
}

func targetPriceForCoefficient(coefficient float64) float64 {
	if coefficient <= 0 {
		return 0
	}
	return 1 / coefficient
}

func bestCoefficientFromReason(reason string) float64 {
	for _, part := range strings.Split(reason, ";") {
		part = strings.TrimSpace(part)
		raw, ok := strings.CutPrefix(part, "best_coefficient=")
		if !ok {
			continue
		}
		value, err := strconv.ParseFloat(raw, 64)
		if err == nil {
			return value
		}
	}
	return 0
}
