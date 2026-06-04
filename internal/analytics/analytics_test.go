package analytics

import (
	"testing"
	"time"

	"btc-paper-simulator/internal/rounds"
	"btc-paper-simulator/internal/storage"
	"btc-paper-simulator/internal/strategy"
)

func boolPtr(v bool) *bool { return &v }

func TestBuildSummary(t *testing.T) {
	predictions := []storage.Prediction{
		{Prediction: strategy.DirectionUP, PnL: 10, WasCorrect: boolPtr(true), Confidence: 0.9},
		{Prediction: strategy.DirectionDOWN, PnL: -10, WasCorrect: boolPtr(false), Confidence: 0.9},
		{Prediction: strategy.DirectionUP, PnL: 10, WasCorrect: boolPtr(true), Confidence: 0.5},
	}
	summary := BuildSummary(predictions, 0)
	if summary.TotalPredictions != 3 {
		t.Fatalf("expected 3 predictions, got %d", summary.TotalPredictions)
	}
	if summary.WinRate < 0.66 || summary.WinRate > 0.67 {
		t.Fatalf("expected win rate ~0.66, got %f", summary.WinRate)
	}
	if summary.VirtualBalance != 10 {
		t.Fatalf("expected balance 10, got %f", summary.VirtualBalance)
	}
	if summary.LongestWinStreak != 1 {
		t.Fatalf("expected longest win streak 1, got %d", summary.LongestWinStreak)
	}
}

func TestClassifyMistake(t *testing.T) {
	p := storage.Prediction{
		ID:           1,
		RoundID:      1,
		CreatedAt:    time.Now(),
		Prediction:   strategy.DirectionUP,
		Confidence:   0.95,
		FeaturesJSON: `{"momentum_1m":0.001,"momentum_3m":0.002,"momentum_5m":0.003,"volatility_5m":0.001}`,
	}
	category, _ := ClassifyMistake(p, rounds.ResultDOWN)
	if category != "overconfidence" {
		t.Fatalf("expected overconfidence, got %s", category)
	}
}

func TestBuildDiagnostics(t *testing.T) {
	predictions := []storage.Prediction{
		{
			Prediction:   strategy.DirectionUP,
			WasCorrect:   boolPtr(true),
			Score:        2,
			FeaturesJSON: `{"volatility_5m":0.00003}`,
			Reason:       "raw_score=2",
		},
		{
			Prediction:   strategy.DirectionUP,
			WasCorrect:   boolPtr(false),
			Score:        2,
			FeaturesJSON: `{"volatility_5m":0.00009}`,
			Reason:       "raw_score=2; elevated_5m_volatility",
		},
		{
			Prediction: strategy.DirectionDOWN,
			WasCorrect: nil,
			Score:      -2,
		},
		{
			Prediction: strategy.DirectionSKIP,
			WasCorrect: nil,
			Score:      0,
		},
	}
	reviews := []storage.MistakeReview{
		{Category: "high_volatility_noise"},
	}

	diag := BuildDiagnostics(predictions, reviews)
	if diag.TotalPredictions != 4 {
		t.Fatalf("expected 4 total predictions, got %d", diag.TotalPredictions)
	}
	if diag.TotalSkips != 1 {
		t.Fatalf("expected 1 skip, got %d", diag.TotalSkips)
	}
	if diag.TotalDirectionalResolved != 2 {
		t.Fatalf("expected 2 resolved directional predictions, got %d", diag.TotalDirectionalResolved)
	}
	if diag.TotalDirectionalOpen != 1 {
		t.Fatalf("expected 1 open directional prediction, got %d", diag.TotalDirectionalOpen)
	}
	if len(diag.ByScore) == 0 || diag.ByScore[0].Score != 2 {
		t.Fatalf("expected score bucket for score=2")
	}
	if len(diag.MistakeCategories) == 0 || diag.MistakeCategories[0].Label != "high_volatility_noise" {
		t.Fatalf("expected high_volatility_noise mistake category")
	}
}
