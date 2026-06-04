package simulator

import (
	"testing"

	"btc-paper-simulator/internal/storage"
	"btc-paper-simulator/internal/strategy"
)

func boolPtr(v bool) *bool {
	return &v
}

func makeResolved(outcomes ...bool) []storage.Prediction {
	items := make([]storage.Prediction, 0, len(outcomes))
	for _, w := range outcomes {
		items = append(items, storage.Prediction{WasCorrect: boolPtr(w)})
	}
	return items
}

func TestComputeAdaptiveMinConfidence_LowWinRateIncreases(t *testing.T) {
	cfg := defaultAutoLearnConfig()
	current := 0.4
	recent := makeResolved(false, true, false, false, true, false, false, false, true, false, false, false)

	next, reason, changed := computeAdaptiveMinConfidence(current, recent, cfg)
	if !changed {
		t.Fatalf("expected config change for low win rate, got unchanged (%s)", reason)
	}
	if next <= current {
		t.Fatalf("expected min confidence increase, got current=%f next=%f", current, next)
	}
}

func TestComputeAdaptiveMinConfidence_HighWinRateDecreases(t *testing.T) {
	cfg := defaultAutoLearnConfig()
	current := 0.5
	recent := makeResolved(true, true, true, false, true, true, true, true, true, false, true, true)

	next, reason, changed := computeAdaptiveMinConfidence(current, recent, cfg)
	if !changed {
		t.Fatalf("expected config change for high win rate, got unchanged (%s)", reason)
	}
	if next >= current {
		t.Fatalf("expected min confidence decrease, got current=%f next=%f", current, next)
	}
}

func TestComputeAdaptiveMinConfidence_LossStreakTriggersIncrease(t *testing.T) {
	cfg := defaultAutoLearnConfig()
	current := 0.4
	recent := makeResolved(true, true, true, true, true, false, false, false)
	cfg.MinTrades = 8

	next, reason, changed := computeAdaptiveMinConfidence(current, recent, cfg)
	if !changed {
		t.Fatalf("expected config change for loss streak, got unchanged (%s)", reason)
	}
	if next <= current {
		t.Fatalf("expected min confidence increase on loss streak, got current=%f next=%f", current, next)
	}
}

func TestComputeAdaptiveMinConfidence_ClampBounds(t *testing.T) {
	cfg := defaultAutoLearnConfig()
	cfg.StepUp = 0.10
	cfg.MinConfidenceFloor = 0.2
	cfg.MaxConfidenceCeil = 0.6

	current := 0.58
	recent := makeResolved(false, false, false, false, false, false, false, false, false, false, false, false)
	next, _, changed := computeAdaptiveMinConfidence(current, recent, cfg)
	if !changed {
		t.Fatalf("expected config change at upper clamp")
	}
	if next != 0.6 {
		t.Fatalf("expected upper clamp at 0.6, got %f", next)
	}
}

func TestComputeAdaptiveThresholds_LowWinRateTightens(t *testing.T) {
	cfg := defaultAutoLearnConfig()
	current := strategy.NormalizeConfig(strategy.Config{
		ActiveUPThreshold:   2,
		ActiveDownThreshold: -1,
	})
	recent := makeResolved(false, true, false, false, true, false, false, false, true, false, false, false)

	up, down, _, changed := computeAdaptiveThresholds(current, recent, cfg)
	if !changed {
		t.Fatalf("expected thresholds to change")
	}
	if up <= current.ActiveUPThreshold {
		t.Fatalf("expected up threshold to increase, got %d", up)
	}
	if down >= current.ActiveDownThreshold {
		t.Fatalf("expected down threshold to decrease, got %d", down)
	}
}

func TestComputeAdaptiveShadowWeights_AdjustsByWinRate(t *testing.T) {
	cfg := defaultAutoLearnConfig()
	current := strategy.NormalizeConfig(strategy.Config{})
	experiments := make([]storage.StrategyExperiment, 0, 80)

	for i := 1; i <= 20; i++ {
		experiments = append(experiments, storage.StrategyExperiment{
			RoundID:      int64(i),
			StrategyName: "baseline_abs2",
			Prediction:   strategy.DirectionUP,
			WasCorrect:   boolPtr(i <= 16),
		})
		experiments = append(experiments, storage.StrategyExperiment{
			RoundID:      int64(i),
			StrategyName: "state_transition_trap_v1",
			Prediction:   strategy.DirectionDOWN,
			WasCorrect:   boolPtr(i <= 4),
		})
	}

	next, _, changed := computeAdaptiveShadowWeights(current, experiments, cfg)
	if !changed {
		t.Fatalf("expected weights to change")
	}
	if next.ShadowWeightBaseline <= current.ShadowWeightBaseline {
		t.Fatalf("expected stronger baseline weight, got %.2f", next.ShadowWeightBaseline)
	}
	if next.ShadowWeightStateTransition >= current.ShadowWeightStateTransition {
		t.Fatalf("expected lower state-transition weight, got %.2f", next.ShadowWeightStateTransition)
	}
}

func TestShouldApplyAutoLearnByResolvedCount(t *testing.T) {
	type tc struct {
		name    string
		current int
		last    int
		cool    int
		want    bool
	}
	cases := []tc{
		{name: "no resolved", current: 0, last: 0, cool: 5, want: false},
		{name: "bootstrap not divisible", current: 21, last: 0, cool: 5, want: false},
		{name: "bootstrap divisible", current: 20, last: 0, cool: 5, want: true},
		{name: "same resolved count", current: 20, last: 20, cool: 5, want: false},
		{name: "new but below cooldown", current: 23, last: 20, cool: 5, want: false},
		{name: "new reaches cooldown", current: 25, last: 20, cool: 5, want: true},
		{name: "cooldown disabled with growth", current: 21, last: 20, cool: 0, want: true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := shouldApplyAutoLearnByResolvedCount(c.current, c.last, c.cool)
			if got != c.want {
				t.Fatalf("got=%v want=%v current=%d last=%d cool=%d", got, c.want, c.current, c.last, c.cool)
			}
		})
	}
}
