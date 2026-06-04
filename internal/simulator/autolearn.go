package simulator

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"btc-paper-simulator/internal/storage"
	"btc-paper-simulator/internal/strategy"
)

type AutoLearnConfig struct {
	Enabled            bool
	Window             int
	MinTrades          int
	CooldownResolved   int
	WinRateLow         float64
	WinRateHigh        float64
	StepUp             float64
	StepDown           float64
	MinConfidenceFloor float64
	MaxConfidenceCeil  float64
	LossStreakTrigger  int
}

func defaultAutoLearnConfig() AutoLearnConfig {
	return AutoLearnConfig{
		Enabled:            true,
		Window:             30,
		MinTrades:          12,
		CooldownResolved:   5,
		WinRateLow:         0.45,
		WinRateHigh:        0.60,
		StepUp:             0.03,
		StepDown:           0.02,
		MinConfidenceFloor: 0.20,
		MaxConfidenceCeil:  0.75,
		LossStreakTrigger:  3,
	}
}

func (e *Engine) applyAutoLearning(ctx context.Context, resolved []storage.Prediction) {
	cfg := e.AutoLearn
	if cfg.Window <= 0 && cfg.MinTrades == 0 && cfg.StepUp == 0 && cfg.StepDown == 0 {
		cfg = defaultAutoLearnConfig()
	}

	if !cfg.Enabled || len(resolved) == 0 {
		return
	}
	if !shouldApplyAutoLearnByResolvedCount(len(resolved), e.lastAutoLearnResolvedCount, cfg.CooldownResolved) {
		return
	}
	if cfg.Window <= 0 {
		return
	}

	window := cfg.Window
	if window > len(resolved) {
		window = len(resolved)
	}
	recent := resolved[len(resolved)-window:]

	current, err := e.Store.GetStrategyConfig(ctx)
	if err != nil {
		log.Printf("autolearn: get current strategy config failed: %v", err)
		return
	}

	next := strategy.NormalizeConfig(current)
	changes := make([]string, 0, 3)

	if nextConfidence, reason, changed := computeAdaptiveMinConfidence(next.MinConfidence, recent, cfg); changed {
		next.MinConfidence = nextConfidence
		changes = append(changes, reason)
	}
	if up, down, reason, changed := computeAdaptiveThresholds(next, recent, cfg); changed {
		next.ActiveUPThreshold = up
		next.ActiveDownThreshold = down
		changes = append(changes, reason)
	}

	experiments, err := e.Store.ListResolvedStrategyExperiments(ctx, cfg.Window*16)
	if err != nil {
		log.Printf("autolearn: list resolved strategy experiments failed: %v", err)
	} else {
		var weightReasons []string
		var weightsChanged bool
		next, weightReasons, weightsChanged = computeAdaptiveShadowWeights(next, experiments, cfg)
		if weightsChanged {
			changes = append(changes, weightReasons...)
		}
	}

	if len(changes) == 0 {
		// Mark count so we don't repeatedly recompute on the same sample.
		e.lastAutoLearnResolvedCount = len(resolved)
		return
	}

	if err := e.Store.UpdateStrategyConfig(ctx, next); err != nil {
		log.Printf("autolearn: update strategy config failed: %v", err)
		return
	}
	e.lastAutoLearnResolvedCount = len(resolved)

	baselineTrades, baselineWinRate := windowStats(recent)
	autolearnEvent, err := e.Store.CreateAutoLearnEvent(ctx, storage.AutoLearnEvent{
		CreatedAt:                nowUTC(),
		Reason:                   strings.Join(changes, "; "),
		BaselineTrades:           baselineTrades,
		BaselineWinRate:          baselineWinRate,
		EvalWindow:               cfg.Window,
		OldMinConfidence:         current.MinConfidence,
		NewMinConfidence:         next.MinConfidence,
		OldActiveUPThreshold:     current.ActiveUPThreshold,
		NewActiveUPThreshold:     next.ActiveUPThreshold,
		OldActiveDownThreshold:   current.ActiveDownThreshold,
		NewActiveDownThreshold:   next.ActiveDownThreshold,
		OldWeightBaseline:        current.ShadowWeightBaseline,
		NewWeightBaseline:        next.ShadowWeightBaseline,
		OldWeightAsymmetric:      current.ShadowWeightAsymmetric,
		NewWeightAsymmetric:      next.ShadowWeightAsymmetric,
		OldWeightHardVolGuard:    current.ShadowWeightHardVolGuard,
		NewWeightHardVolGuard:    next.ShadowWeightHardVolGuard,
		OldWeightStateTransition: current.ShadowWeightStateTransition,
		NewWeightStateTransition: next.ShadowWeightStateTransition,
	})
	if err != nil {
		log.Printf("autolearn: create event failed: %v", err)
	} else {
		e.Broadcast("autolearn_updated", autolearnEvent)
	}

	log.Printf(
		"autolearn: min_conf %.2f->%.2f up_th %d->%d down_th %d->%d weights[b=%.2f a=%.2f h=%.2f s=%.2f] (%s)",
		current.MinConfidence,
		next.MinConfidence,
		current.ActiveUPThreshold,
		next.ActiveUPThreshold,
		current.ActiveDownThreshold,
		next.ActiveDownThreshold,
		next.ShadowWeightBaseline,
		next.ShadowWeightAsymmetric,
		next.ShadowWeightHardVolGuard,
		next.ShadowWeightStateTransition,
		strings.Join(changes, "; "),
	)
}

func shouldApplyAutoLearnByResolvedCount(currentResolved, lastAppliedResolved, cooldown int) bool {
	if currentResolved <= 0 {
		return false
	}
	// Prevent repeated tuning on unchanged samples.
	if currentResolved <= lastAppliedResolved {
		return false
	}
	if cooldown <= 0 {
		return true
	}
	// Bootstrap behavior for first apply in a fresh process.
	if lastAppliedResolved == 0 {
		return currentResolved%cooldown == 0
	}
	return (currentResolved - lastAppliedResolved) >= cooldown
}

func computeAdaptiveMinConfidence(current float64, recent []storage.Prediction, cfg AutoLearnConfig) (float64, string, bool) {
	trades := len(recent)
	if trades == 0 {
		return current, "no_resolved_predictions", false
	}
	if cfg.MinTrades > 0 && trades < cfg.MinTrades {
		return current, "insufficient_window_trades", false
	}

	wins := 0
	lossStreak := 0
	for i := range recent {
		if recent[i].WasCorrect != nil && *recent[i].WasCorrect {
			wins++
		}
	}
	for i := len(recent) - 1; i >= 0; i-- {
		if recent[i].WasCorrect != nil && !*recent[i].WasCorrect {
			lossStreak++
			continue
		}
		break
	}

	winRate := float64(wins) / float64(trades)
	next := current
	reason := ""

	switch {
	case cfg.LossStreakTrigger > 0 && lossStreak >= cfg.LossStreakTrigger:
		next += cfg.StepUp
		reason = fmt.Sprintf("loss_streak=%d", lossStreak)
	case winRate <= cfg.WinRateLow:
		next += cfg.StepUp
		reason = fmt.Sprintf("low_win_rate=%.2f", winRate)
	case winRate >= cfg.WinRateHigh:
		next -= cfg.StepDown
		reason = fmt.Sprintf("high_win_rate=%.2f", winRate)
	default:
		return current, "neutral_zone", false
	}

	next = clamp(next, cfg.MinConfidenceFloor, cfg.MaxConfidenceCeil)
	next = math.Round(next*100) / 100
	if math.Abs(next-current) < 0.0001 {
		return current, "already_at_bound", false
	}
	return next, reason, true
}

func clamp(v, lo, hi float64) float64 {
	if lo > hi {
		return v
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func windowStats(recent []storage.Prediction) (int, float64) {
	if len(recent) == 0 {
		return 0, 0
	}
	wins := 0
	for i := range recent {
		if recent[i].WasCorrect != nil && *recent[i].WasCorrect {
			wins++
		}
	}
	return len(recent), float64(wins) / float64(len(recent))
}

func nowUTC() (t time.Time) {
	return time.Now().UTC()
}

func computeAdaptiveThresholds(current strategy.Config, recent []storage.Prediction, cfg AutoLearnConfig) (int, int, string, bool) {
	trades := len(recent)
	if trades == 0 || (cfg.MinTrades > 0 && trades < cfg.MinTrades) {
		return current.ActiveUPThreshold, current.ActiveDownThreshold, "insufficient_trades_thresholds", false
	}

	wins := 0
	lossStreak := 0
	for i := range recent {
		if recent[i].WasCorrect != nil && *recent[i].WasCorrect {
			wins++
		}
	}
	for i := len(recent) - 1; i >= 0; i-- {
		if recent[i].WasCorrect != nil && !*recent[i].WasCorrect {
			lossStreak++
			continue
		}
		break
	}

	winRate := float64(wins) / float64(trades)
	up := current.ActiveUPThreshold
	down := current.ActiveDownThreshold
	reason := ""

	switch {
	case cfg.LossStreakTrigger > 0 && lossStreak >= cfg.LossStreakTrigger:
		up = minInt(3, up+1)
		down = maxInt(-3, down-1)
		reason = fmt.Sprintf("thresholds_more_conservative_loss_streak=%d", lossStreak)
	case winRate <= cfg.WinRateLow:
		up = minInt(3, up+1)
		down = maxInt(-3, down-1)
		reason = fmt.Sprintf("thresholds_more_conservative_low_win_rate=%.2f", winRate)
	case winRate >= cfg.WinRateHigh:
		up = maxInt(1, up-1)
		down = minInt(-1, down+1)
		reason = fmt.Sprintf("thresholds_more_aggressive_high_win_rate=%.2f", winRate)
	default:
		return up, down, "thresholds_neutral", false
	}

	if up == current.ActiveUPThreshold && down == current.ActiveDownThreshold {
		return up, down, "thresholds_at_bound", false
	}
	return up, down, reason, true
}

func computeAdaptiveShadowWeights(current strategy.Config, experiments []storage.StrategyExperiment, cfg AutoLearnConfig) (strategy.Config, []string, bool) {
	if len(experiments) == 0 {
		return current, nil, false
	}

	roundSet := make(map[int64]bool, cfg.Window)
	for i := len(experiments) - 1; i >= 0 && len(roundSet) < cfg.Window; i-- {
		roundSet[experiments[i].RoundID] = true
	}
	if len(roundSet) == 0 {
		return current, nil, false
	}

	type counter struct {
		trades int
		wins   int
	}
	byStrategy := map[string]*counter{
		"baseline_abs2":            {},
		"asym_up2_down1":           {},
		"hard_vol_guard_up2_down1": {},
		"state_transition_trap_v1": {},
	}
	for _, item := range experiments {
		if !roundSet[item.RoundID] {
			continue
		}
		if item.Prediction == strategy.DirectionSKIP {
			continue
		}
		bucket, ok := byStrategy[item.StrategyName]
		if !ok {
			continue
		}
		bucket.trades++
		if item.WasCorrect != nil && *item.WasCorrect {
			bucket.wins++
		}
	}

	minTradesForWeight := maxInt(3, cfg.MinTrades/3)
	next := current
	reasons := make([]string, 0, 4)
	changed := false

	adjust := func(name string, currentWeight float64) (float64, bool, string) {
		c := byStrategy[name]
		if c == nil || c.trades < minTradesForWeight {
			return currentWeight, false, ""
		}
		winRate := float64(c.wins) / float64(c.trades)
		target := clamp(1.0+(winRate-0.5)*1.6, 0.5, 1.8)
		nextWeight := math.Round((currentWeight*0.7+target*0.3)*100) / 100
		if math.Abs(nextWeight-currentWeight) < 0.05 {
			return currentWeight, false, ""
		}
		return nextWeight, true, fmt.Sprintf("%s_weight=%.2f(win_rate=%.2f,trades=%d)", name, nextWeight, winRate, c.trades)
	}

	if w, ok, reason := adjust("baseline_abs2", next.ShadowWeightBaseline); ok {
		next.ShadowWeightBaseline = w
		reasons = append(reasons, reason)
		changed = true
	}
	if w, ok, reason := adjust("asym_up2_down1", next.ShadowWeightAsymmetric); ok {
		next.ShadowWeightAsymmetric = w
		reasons = append(reasons, reason)
		changed = true
	}
	if w, ok, reason := adjust("hard_vol_guard_up2_down1", next.ShadowWeightHardVolGuard); ok {
		next.ShadowWeightHardVolGuard = w
		reasons = append(reasons, reason)
		changed = true
	}
	if w, ok, reason := adjust("state_transition_trap_v1", next.ShadowWeightStateTransition); ok {
		next.ShadowWeightStateTransition = w
		reasons = append(reasons, reason)
		changed = true
	}

	next = strategy.NormalizeConfig(next)
	return next, reasons, changed
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
