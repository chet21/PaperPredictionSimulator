package simulator

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"btc-paper-simulator/internal/rounds"
	"btc-paper-simulator/internal/storage"
	"btc-paper-simulator/internal/strategy"
)

func TestPlanLiveTradeReady(t *testing.T) {
	now := time.Date(2026, 6, 4, 12, 0, 0, 0, time.UTC)
	price := 0.47
	cost := 1.0

	plan := PlanLiveTrade(
		LiveTradingConfig{
			Enabled:         true,
			Mode:            "dry_run",
			OrderType:       "FOK",
			MinConfidence:   0.6,
			MaxAmount:       1,
			MaxPrice:        0.5,
			MinRoundSeconds: 30,
		},
		&rounds.Round{ID: 10, StartTime: now, EndTime: now.Add(5 * time.Minute)},
		storage.Prediction{
			ID:         20,
			RoundID:    10,
			Prediction: strategy.DirectionUP,
			Confidence: 0.7,
			Reason:     "test_signal",
		},
		PaperPolymarketEntry{
			Status:         "filled",
			MarketSlug:     "btc-updown-5m-test",
			UpTokenID:      "up-token",
			EffectivePrice: &price,
			Cost:           &cost,
		},
		now,
	)

	if plan.Status != "ready" {
		t.Fatalf("expected ready, got %s (%s)", plan.Status, plan.Reason)
	}
	if plan.Request == nil {
		t.Fatalf("expected live request")
	}
	if plan.Request.TokenID != "up-token" {
		t.Fatalf("unexpected token id: %s", plan.Request.TokenID)
	}
}

func TestPlanLiveTradeBlocksRiskFailures(t *testing.T) {
	now := time.Date(2026, 6, 4, 12, 0, 0, 0, time.UTC)
	price := 0.47
	cost := 2.0

	plan := PlanLiveTrade(
		LiveTradingConfig{
			Enabled:         true,
			Mode:            "dry_run",
			MinConfidence:   0.6,
			MaxAmount:       1,
			MaxPrice:        0.5,
			MinRoundSeconds: 30,
		},
		&rounds.Round{ID: 10, StartTime: now, EndTime: now.Add(5 * time.Minute)},
		storage.Prediction{
			ID:         20,
			RoundID:    10,
			Prediction: strategy.DirectionUP,
			Confidence: 0.7,
		},
		PaperPolymarketEntry{
			Status:         "filled",
			MarketSlug:     "btc-updown-5m-test",
			UpTokenID:      "up-token",
			EffectivePrice: &price,
			Cost:           &cost,
		},
		now,
	)

	if plan.Status != "blocked" || plan.Reason != "entry_amount_exceeds_live_max" {
		t.Fatalf("expected amount block, got %s (%s)", plan.Status, plan.Reason)
	}
}

func TestPlanLiveTradeBlocksLateRound(t *testing.T) {
	now := time.Date(2026, 6, 4, 12, 4, 40, 0, time.UTC)
	price := 0.47
	cost := 1.0

	plan := PlanLiveTrade(
		LiveTradingConfig{
			Enabled:         true,
			Mode:            "dry_run",
			MinConfidence:   0.6,
			MaxAmount:       1,
			MaxPrice:        0.5,
			MinRoundSeconds: 30,
		},
		&rounds.Round{ID: 10, StartTime: now.Add(-4 * time.Minute), EndTime: now.Add(20 * time.Second)},
		storage.Prediction{
			ID:         20,
			RoundID:    10,
			Prediction: strategy.DirectionUP,
			Confidence: 0.7,
		},
		PaperPolymarketEntry{
			Status:         "filled",
			MarketSlug:     "btc-updown-5m-test",
			UpTokenID:      "up-token",
			EffectivePrice: &price,
			Cost:           &cost,
		},
		now,
	)

	if plan.Status != "blocked" || plan.Reason != "round_too_close_to_end" {
		t.Fatalf("expected late-round block, got %s (%s)", plan.Status, plan.Reason)
	}
}

func TestExecuteLiveTradeSendsExecutorSecret(t *testing.T) {
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Executor-Secret"); got != "shared-secret" {
			t.Fatalf("expected executor secret header, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(LiveTradeResponse{Status: "submitted", OrderID: "order-1"}); err != nil {
			t.Fatalf("write response: %v", err)
		}
	}))
	defer server.Close()

	resp, body, err := ExecuteLiveTrade(ctx, LiveTradingConfig{
		Enabled:        true,
		Mode:           "webhook",
		ExecutorURL:    server.URL,
		ExecutorSecret: "shared-secret",
		Timeout:        time.Second,
	}, LiveTradeRequest{
		PredictionID: 1,
		RoundID:      2,
		Source:       "active",
		StrategyName: "active",
		MarketSlug:   "btc-updown-5m-test",
		TokenID:      "token",
		Prediction:   strategy.DirectionUP,
		Side:         "BUY",
		OrderType:    "FOK",
		Amount:       1,
		MaxPrice:     0.47,
		Confidence:   0.7,
		RoundStart:   time.Now().UTC(),
		RoundEnd:     time.Now().UTC().Add(5 * time.Minute),
	})
	if err != nil {
		t.Fatalf("execute live trade: %v", err)
	}
	if body == "" {
		t.Fatalf("expected serialized request body")
	}
	if resp.Status != "submitted" || resp.OrderID != "order-1" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestExecuteShadowLiveTradeCreatesDryRunRecord(t *testing.T) {
	ctx := context.Background()
	store, err := storage.New(filepath.Join(t.TempDir(), "simulator.db"))
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()
	if _, err := store.UpdateExecutionSettings(ctx, storage.ExecutionSettings{Mode: "dry_run"}); err != nil {
		t.Fatalf("update execution settings: %v", err)
	}

	now := time.Now().UTC()
	round, err := store.CreateRound(ctx, now.Add(-time.Minute), now.Add(4*time.Minute), 100)
	if err != nil {
		t.Fatalf("create round: %v", err)
	}
	prediction, err := store.CreatePrediction(ctx, storage.Prediction{
		RoundID:       round.ID,
		CreatedAt:     now,
		Prediction:    strategy.DirectionSKIP,
		Confidence:    0,
		Score:         0,
		VirtualAmount: 1,
		FeaturesJSON:  "{}",
		Reason:        "active_skip",
	})
	if err != nil {
		t.Fatalf("create prediction: %v", err)
	}
	experiment, err := store.CreateStrategyExperiment(ctx, storage.StrategyExperiment{
		RoundID:      round.ID,
		CreatedAt:    now,
		StrategyName: "baseline_abs2",
		Prediction:   strategy.DirectionUP,
		Confidence:   0.7,
		Score:        2,
		FeaturesJSON: "{}",
		Reason:       "shadow_signal",
	})
	if err != nil {
		t.Fatalf("create experiment: %v", err)
	}

	price := 0.47
	cost := 1.0
	engine := Engine{
		Store: store,
		LiveTrading: LiveTradingConfig{
			Enabled:         true,
			Mode:            "dry_run",
			OrderType:       "FOK",
			MinConfidence:   0.6,
			MaxAmount:       1,
			MaxPrice:        0.5,
			MinRoundSeconds: 30,
		},
	}
	engine.executeShadowLiveTrade(ctx, round, *prediction, *experiment, PaperPolymarketEntry{
		Status:         "filled",
		MarketSlug:     "btc-updown-5m-test",
		UpTokenID:      "up-token",
		EffectivePrice: &price,
		Cost:           &cost,
	})

	items, err := store.ListTradeExecutions(ctx, 10)
	if err != nil {
		t.Fatalf("list executions: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected one execution record, got %d", len(items))
	}
	got := items[0]
	if got.Status != "dry_run" {
		t.Fatalf("expected dry_run status, got %s", got.Status)
	}
	if got.Source != "shadow" {
		t.Fatalf("expected shadow source, got %s", got.Source)
	}
	if got.StrategyName != "baseline_abs2" {
		t.Fatalf("unexpected strategy name: %s", got.StrategyName)
	}
	if got.ExperimentID == nil || *got.ExperimentID != experiment.ID {
		t.Fatalf("expected experiment id %d, got %+v", experiment.ID, got.ExperimentID)
	}
	if got.Prediction != strategy.DirectionUP {
		t.Fatalf("expected UP prediction, got %s", got.Prediction)
	}
	if got.TokenID != "up-token" {
		t.Fatalf("expected up token, got %s", got.TokenID)
	}
}

func TestExecutionSettingsDisabledSuppressesExecutionRecords(t *testing.T) {
	ctx := context.Background()
	store, err := storage.New(filepath.Join(t.TempDir(), "simulator.db"))
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer store.Close()

	if _, err := store.UpdateExecutionSettings(ctx, storage.ExecutionSettings{Mode: "disabled"}); err != nil {
		t.Fatalf("update execution settings: %v", err)
	}

	now := time.Now().UTC()
	round := &rounds.Round{ID: 10, StartTime: now, EndTime: now.Add(5 * time.Minute)}
	price := 0.47
	cost := 1.0
	engine := Engine{
		Store: store,
		LiveTrading: LiveTradingConfig{
			Enabled:         true,
			Mode:            "dry_run",
			MinConfidence:   0.6,
			MaxAmount:       1,
			MaxPrice:        0.5,
			MinRoundSeconds: 30,
		},
	}
	engine.executeLiveTrade(ctx, round, storage.Prediction{
		ID:         1,
		RoundID:    round.ID,
		Prediction: strategy.DirectionUP,
		Confidence: 0.7,
	}, PaperPolymarketEntry{
		Status:         "filled",
		MarketSlug:     "btc-updown-5m-test",
		UpTokenID:      "up-token",
		EffectivePrice: &price,
		Cost:           &cost,
	})

	items, err := store.ListTradeExecutions(ctx, 10)
	if err != nil {
		t.Fatalf("list executions: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("expected no execution records while disabled, got %d", len(items))
	}
}
