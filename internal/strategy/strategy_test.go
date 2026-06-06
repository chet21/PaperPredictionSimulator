package strategy

import (
	"strings"
	"testing"
	"time"

	"btc-paper-simulator/internal/marketdata"
)

func sampleTicks(now time.Time, prices []float64) []marketdata.PriceTick {
	ticks := make([]marketdata.PriceTick, 0, len(prices))
	start := now.Add(-time.Duration(len(prices)-1) * time.Minute)
	for i, p := range prices {
		ticks = append(ticks, marketdata.PriceTick{Timestamp: start.Add(time.Duration(i) * time.Minute), Price: p, Source: "test"})
	}
	return ticks
}

func TestCalculateMomentum(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	ticks := sampleTicks(now, []float64{100, 101, 102, 103, 104, 105})
	m := CalculateMomentum(ticks, 5*time.Minute, now)
	if m <= 0 {
		t.Fatalf("expected positive momentum, got %f", m)
	}
}

func TestCalculateVolatility(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	lowVar := sampleTicks(now, []float64{100, 100.1, 100.2, 100.3, 100.4, 100.5})
	highVar := sampleTicks(now, []float64{100, 104, 97, 105, 96, 108})
	v1 := CalculateVolatility(lowVar, 5*time.Minute, now)
	v2 := CalculateVolatility(highVar, 5*time.Minute, now)
	if v2 <= v1 {
		t.Fatalf("expected high volatility > low volatility, got %f <= %f", v2, v1)
	}
}

func TestStrategyDecision(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	ticks := sampleTicks(now, []float64{100, 101, 102, 103, 104, 105})
	v1 := V1{Config: Config{MinConfidence: 0.1, VirtualAmount: 10}}
	decision := v1.DecideWithRule(now, ticks, AsymmetricRule())
	if decision.Prediction != DirectionUP {
		t.Fatalf("expected UP prediction, got %s", decision.Prediction)
	}
}

func TestConfidenceCalculation(t *testing.T) {
	if got := CalculateConfidence(0); got != 0 {
		t.Fatalf("expected 0, got %f", got)
	}
	if got := CalculateConfidence(2); got < 0.66 || got > 0.67 {
		t.Fatalf("expected approx 0.66, got %f", got)
	}
	if got := CalculateConfidence(10); got != 0.8 {
		t.Fatalf("expected capped 0.8, got %f", got)
	}
}

func TestActiveRuleUsesAsymmetricDownThreshold(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	ticks := sampleTicks(now, []float64{105, 104, 103, 102, 101, 100})
	v1 := V1{Config: Config{MinConfidence: 0.1, VirtualAmount: 10}}
	decision := v1.DecideWithRule(now, ticks, AsymmetricRule())
	if decision.Prediction != DirectionDOWN {
		t.Fatalf("expected DOWN prediction for asymmetric rule, got %s", decision.Prediction)
	}
}

func TestHardVolGuardRuleSkipsHighVolatility(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	ticks := sampleTicks(now, []float64{100, 104, 97, 105, 96, 108})
	v1 := V1{Config: Config{MinConfidence: 0.1, VirtualAmount: 10}}
	decision := v1.DecideWithRule(now, ticks, HardVolGuardRule())
	if decision.Prediction != DirectionSKIP {
		t.Fatalf("expected SKIP for hard volatility guard, got %s", decision.Prediction)
	}
}

func TestStateTransitionTrapRuleReturnsDirectionalSignalOnPersistentMomentum(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	ticks := sampleTicks(now, []float64{100, 100.25, 100.5, 100.75, 101.0, 101.25})
	v1 := V1{Config: Config{MinConfidence: 0.4, VirtualAmount: 10}}
	decision := v1.DecideWithRule(now, ticks, StateTransitionTrapRule())
	if decision.Prediction == DirectionSKIP {
		t.Fatalf("expected non-SKIP signal for persistent one-sided transitions, got %s", decision.Prediction)
	}
}

func TestActiveRuleForConfigUsesDynamicThresholds(t *testing.T) {
	cfg := Config{
		ActiveUPThreshold:   3,
		ActiveDownThreshold: -2,
	}
	rule := ActiveRuleForConfig(cfg)
	if rule.UPThreshold != 3 || rule.DOWNThreshold != -2 {
		t.Fatalf("expected dynamic thresholds 3/-2, got %d/%d", rule.UPThreshold, rule.DOWNThreshold)
	}
}

func TestSessionRouterSkipsMorningWarsawSession(t *testing.T) {
	now := time.Date(2026, 6, 2, 6, 0, 0, 0, time.UTC) // 08:00 Warsaw.
	ticks := sampleTicks(now, []float64{100, 99.8, 99.6, 99.4, 99.2, 99})
	v1 := V1{Config: Config{MinConfidence: 0.1, VirtualAmount: 10}}
	decision := v1.DecideWithRule(now, ticks, SessionRouterRule())
	if decision.Prediction != DirectionSKIP {
		t.Fatalf("expected morning session router SKIP, got %s", decision.Prediction)
	}
	if !strings.Contains(decision.Reason, "session=morning_skip") {
		t.Fatalf("expected morning reason, got %s", decision.Reason)
	}
}

func TestSessionRouterUsesHardVolGuardAtNight(t *testing.T) {
	now := time.Date(2026, 6, 1, 21, 0, 0, 0, time.UTC) // 23:00 Warsaw.
	ticks := sampleTicks(now, []float64{105, 104, 103, 102, 101, 100})
	v1 := V1{Config: Config{MinConfidence: 0.1, VirtualAmount: 10}}
	decision := v1.DecideWithRule(now, ticks, SessionRouterRule())
	if decision.Prediction != DirectionDOWN {
		t.Fatalf("expected night hard-vol route DOWN, got %s", decision.Prediction)
	}
	if !strings.Contains(decision.Reason, "session=night_hard_vol_guard") {
		t.Fatalf("expected night route reason, got %s", decision.Reason)
	}
}

func TestPrecisionEnsembleConfirmsAlignedDownConsensus(t *testing.T) {
	now := time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC)
	ticks := sampleTicks(now, []float64{105, 104.9, 104.8, 104.7, 104.6, 104.5})
	v1 := V1{Config: Config{MinConfidence: 0.1, VirtualAmount: 10}}
	decision := v1.DecideWithRule(now, ticks, PrecisionEnsembleRule())
	if decision.Prediction != DirectionDOWN {
		t.Fatalf("expected precision ensemble DOWN, got %s (%s)", decision.Prediction, decision.Reason)
	}
	if !strings.Contains(decision.Reason, "precision_down_confirmed") {
		t.Fatalf("expected precision confirmation reason, got %s", decision.Reason)
	}
}

func TestPrecisionEnsembleBlocksUpByDefault(t *testing.T) {
	now := time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC)
	ticks := sampleTicks(now, []float64{100, 100.1, 100.2, 100.3, 100.4, 100.5})
	v1 := V1{Config: Config{MinConfidence: 0.1, VirtualAmount: 10}}
	decision := v1.DecideWithRule(now, ticks, PrecisionEnsembleRule())
	if decision.Prediction != DirectionSKIP {
		t.Fatalf("expected precision ensemble to skip UP setup, got %s (%s)", decision.Prediction, decision.Reason)
	}
	if !strings.Contains(decision.Reason, "precision_up_blocked_by_history") {
		t.Fatalf("expected UP block reason, got %s", decision.Reason)
	}
}
