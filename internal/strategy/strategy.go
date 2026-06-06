package strategy

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"btc-paper-simulator/internal/marketdata"
)

type Direction string

const (
	DirectionUP   Direction = "UP"
	DirectionDOWN Direction = "DOWN"
	DirectionSKIP Direction = "SKIP"
)

type Config struct {
	MinConfidence                 float64 `json:"min_confidence"`
	VirtualAmount                 float64 `json:"virtual_amount"`
	PaperEntryAmount              float64 `json:"paper_entry_amount"`
	PaperWaitForTargetCoefficient bool    `json:"paper_wait_for_target_coefficient"`
	PaperTargetCoefficient        float64 `json:"paper_target_coefficient"`
	PaperTrailAfterTarget         bool    `json:"paper_trail_after_target"`
	PaperTrailingReversalPct      float64 `json:"paper_trailing_reversal_pct"`
	ActiveUPThreshold             int     `json:"active_up_threshold"`
	ActiveDownThreshold           int     `json:"active_down_threshold"`
	ShadowWeightBaseline          float64 `json:"shadow_weight_baseline"`
	ShadowWeightAsymmetric        float64 `json:"shadow_weight_asymmetric"`
	ShadowWeightHardVolGuard      float64 `json:"shadow_weight_hard_vol_guard"`
	ShadowWeightStateTransition   float64 `json:"shadow_weight_state_transition"`
	ShadowEntryBaseline           bool    `json:"shadow_entry_baseline"`
	ShadowEntryAsymmetric         bool    `json:"shadow_entry_asymmetric"`
	ShadowEntryHardVolGuard       bool    `json:"shadow_entry_hard_vol_guard"`
	ShadowEntryStateTransition    bool    `json:"shadow_entry_state_transition"`
	ShadowEntrySessionRouter      bool    `json:"shadow_entry_session_router"`
	ShadowEntryPrecisionEnsemble  bool    `json:"shadow_entry_precision_ensemble"`
	ShadowTradeBaseline           bool    `json:"shadow_trade_baseline"`
	ShadowTradeAsymmetric         bool    `json:"shadow_trade_asymmetric"`
	ShadowTradeHardVolGuard       bool    `json:"shadow_trade_hard_vol_guard"`
	ShadowTradeStateTransition    bool    `json:"shadow_trade_state_transition"`
	ShadowTradeSessionRouter      bool    `json:"shadow_trade_session_router"`
	ShadowTradePrecisionEnsemble  bool    `json:"shadow_trade_precision_ensemble"`
}

type Features struct {
	Momentum1m   float64 `json:"momentum_1m"`
	Momentum3m   float64 `json:"momentum_3m"`
	Momentum5m   float64 `json:"momentum_5m"`
	Volatility5m float64 `json:"volatility_5m"`
}

type Decision struct {
	Prediction   Direction `json:"prediction"`
	Score        int       `json:"score"`
	Confidence   float64   `json:"confidence"`
	FeaturesJSON string    `json:"features_json"`
	Reason       string    `json:"reason"`
}

type V1 struct {
	Config Config
}

type Rule struct {
	Name                    string  `json:"name"`
	Mode                    string  `json:"mode"`
	UPThreshold             int     `json:"up_threshold"`
	DOWNThreshold           int     `json:"down_threshold"`
	HardVolatilitySkipAbove float64 `json:"hard_volatility_skip_above"`
}

const (
	momentumThreshold             = 0.0004
	elevatedVolThreshold          = 0.00008
	hardVolatilityThreshold       = 0.00015
	maxConfidenceCap              = 0.8
	defaultActiveUPThreshold      = 2
	defaultActiveDownThreshold    = -1
	defaultShadowWeight           = 1.0
	defaultPaperEntryAmount       = 1.0
	defaultPaperTargetCoefficient = 2.1
	defaultTrailingReversalPct    = 3.0
	minAllowedActiveUPThreshold   = 1
	maxAllowedActiveUPThreshold   = 3
	minAllowedActiveDownThreshold = -3
	maxAllowedActiveDownThreshold = -1
)

func (s V1) Decide(now time.Time, ticks []marketdata.PriceTick) Decision {
	return s.DecideWithRule(now, ticks, ActiveRuleForConfig(s.Config))
}

func (s V1) DecideWithRule(now time.Time, ticks []marketdata.PriceTick, rule Rule) Decision {
	f := Features{
		Momentum1m:   CalculateMomentum(ticks, 1*time.Minute, now),
		Momentum3m:   CalculateMomentum(ticks, 3*time.Minute, now),
		Momentum5m:   CalculateMomentum(ticks, 5*time.Minute, now),
		Volatility5m: CalculateVolatility(ticks, 5*time.Minute, now),
	}

	score, modeReasons, modeConfidence := scoreByRuleMode(rule, f, ticks, now)
	prediction := toPrediction(score, rule)
	confidence := CalculateConfidence(score)
	if modeConfidence != nil {
		confidence = *modeConfidence
	}

	reasons := []string{fmt.Sprintf("rule=%s", rule.Name), fmt.Sprintf("raw_score=%d", score)}
	reasons = append(reasons, modeReasons...)
	if f.Volatility5m > elevatedVolThreshold {
		reasons = append(reasons, "elevated_5m_volatility")
	}
	if rule.HardVolatilitySkipAbove > 0 && f.Volatility5m > rule.HardVolatilitySkipAbove {
		prediction = DirectionSKIP
		reasons = append(reasons, "hard_volatility_skip")
	}
	if confidence < s.Config.MinConfidence {
		prediction = DirectionSKIP
		reasons = append(reasons, "below_min_confidence")
	}

	featuresJSON, _ := json.Marshal(f)
	return Decision{
		Prediction:   prediction,
		Score:        score,
		Confidence:   confidence,
		FeaturesJSON: string(featuresJSON),
		Reason:       strings.Join(reasons, "; "),
	}
}

func scoreByRuleMode(rule Rule, f Features, ticks []marketdata.PriceTick, now time.Time) (int, []string, *float64) {
	switch rule.Mode {
	case "state_transition":
		return scoreFromStateTransitions(f, ticks, now)
	case "session_router":
		return scoreFromSessionRouter(f, ticks, now)
	case "precision_ensemble":
		return scoreFromPrecisionEnsemble(f, ticks, now)
	default:
		return scoreFromFeatures(f), nil, nil
	}
}

func CalculateMomentum(ticks []marketdata.PriceTick, window time.Duration, now time.Time) float64 {
	if len(ticks) == 0 {
		return 0
	}
	cutoff := now.Add(-window)
	recent := filterTicks(ticks, cutoff, now)
	if len(recent) < 2 {
		return 0
	}
	open := recent[0].Price
	close := recent[len(recent)-1].Price
	if open == 0 {
		return 0
	}
	return (close - open) / open
}

func CalculateVolatility(ticks []marketdata.PriceTick, window time.Duration, now time.Time) float64 {
	if len(ticks) < 3 {
		return 0
	}
	cutoff := now.Add(-window)
	recent := filterTicks(ticks, cutoff, now)
	if len(recent) < 3 {
		return 0
	}

	returns := make([]float64, 0, len(recent)-1)
	for i := 1; i < len(recent); i++ {
		prev := recent[i-1].Price
		if prev == 0 {
			continue
		}
		r := (recent[i].Price - prev) / prev
		returns = append(returns, r)
	}
	if len(returns) < 2 {
		return 0
	}

	var sum float64
	for _, r := range returns {
		sum += r
	}
	mean := sum / float64(len(returns))

	var variance float64
	for _, r := range returns {
		delta := r - mean
		variance += delta * delta
	}
	variance /= float64(len(returns) - 1)
	return math.Sqrt(variance)
}

func CalculateConfidence(score int) float64 {
	value := math.Abs(float64(score)) / 3.0
	if value > maxConfidenceCap {
		return maxConfidenceCap
	}
	return value
}

func scoreFromFeatures(f Features) int {
	score := 0

	for _, m := range []float64{f.Momentum1m, f.Momentum3m, f.Momentum5m} {
		switch {
		case m > momentumThreshold:
			score++
		case m < -momentumThreshold:
			score--
		}
	}

	if f.Volatility5m > elevatedVolThreshold {
		if score > 0 {
			score--
		} else if score < 0 {
			score++
		}
	}
	return score
}

func scoreFromStateTransitions(f Features, ticks []marketdata.PriceTick, now time.Time) (int, []string, *float64) {
	recent := filterTicks(ticks, now.Add(-5*time.Minute), now)
	if len(recent) < 6 {
		return 0, []string{"state_transition_insufficient_data"}, nil
	}

	states := make([]int, 0, len(recent)-1)
	for i := 1; i < len(recent); i++ {
		prev := recent[i-1].Price
		if prev == 0 {
			continue
		}
		ret := (recent[i].Price - prev) / prev
		states = append(states, returnToState(ret))
	}
	if len(states) < 5 {
		return 0, []string{"state_transition_insufficient_states"}, nil
	}

	const stateCount = 5
	var transitions [stateCount][stateCount]int
	var outgoing [stateCount]int
	for i := 1; i < len(states); i++ {
		from := states[i-1]
		to := states[i]
		if from < 0 || from >= stateCount || to < 0 || to >= stateCount {
			continue
		}
		transitions[from][to]++
		outgoing[from]++
	}

	last := states[len(states)-1]
	totalOut := outgoing[last]
	if totalOut == 0 {
		return 0, []string{"state_transition_no_outgoing"}, nil
	}

	pUp := float64(transitions[last][3]+transitions[last][4]) / float64(totalOut)
	pDown := float64(transitions[last][0]+transitions[last][1]) / float64(totalOut)
	probDiff := pUp - pDown

	score := 0
	switch {
	case probDiff >= 0.18:
		score += 2
	case probDiff >= 0.08:
		score++
	case probDiff <= -0.18:
		score -= 2
	case probDiff <= -0.08:
		score--
	}

	imbalance := directionalImbalance(states)
	switch {
	case imbalance >= 3:
		score++
	case imbalance <= -3:
		score--
	}

	alignedUp := f.Momentum1m > momentumThreshold && f.Momentum3m > momentumThreshold && f.Momentum5m > momentumThreshold
	alignedDown := f.Momentum1m < -momentumThreshold && f.Momentum3m < -momentumThreshold && f.Momentum5m < -momentumThreshold
	if alignedUp {
		score++
	}
	if alignedDown {
		score--
	}

	// Contrarian trap: a sharp 1m push against weak 5m direction in noisy regime.
	if f.Momentum1m > 0.0008 && f.Momentum5m <= 0 && f.Volatility5m > elevatedVolThreshold && pDown >= 0.45 {
		score -= 2
	}
	if f.Momentum1m < -0.0008 && f.Momentum5m >= 0 && f.Volatility5m > elevatedVolThreshold && pUp >= 0.45 {
		score += 2
	}

	reasons := []string{
		fmt.Sprintf("transition_p_up=%.2f", pUp),
		fmt.Sprintf("transition_p_down=%.2f", pDown),
		fmt.Sprintf("transition_imbalance=%d", imbalance),
	}

	edge := math.Abs(probDiff)
	imbalanceStrength := math.Min(3, math.Abs(float64(imbalance)))
	confidence := 0.20 + edge*2.2 + imbalanceStrength*0.08
	if confidence > maxConfidenceCap {
		confidence = maxConfidenceCap
	}
	if confidence < 0 {
		confidence = 0
	}
	reasons = append(reasons, fmt.Sprintf("mode_confidence=%.2f", confidence))
	return score, reasons, &confidence
}

func scoreFromSessionRouter(f Features, ticks []marketdata.PriceTick, now time.Time) (int, []string, *float64) {
	hour := warsawHour(now)
	reasons := []string{fmt.Sprintf("session_hour=%02d", hour)}

	if hour >= 7 && hour < 12 {
		return 0, append(reasons, "session=morning_skip"), ptrFloat(0)
	}

	sourceRule := StateTransitionTrapRule()
	sessionName := "day_state_transition"
	if hour >= 22 || hour < 7 {
		sourceRule = HardVolGuardRule()
		sessionName = "night_hard_vol_guard"
		if f.Volatility5m > hardVolatilityThreshold {
			return 0, append(reasons, "session="+sessionName, "routed_hard_volatility_skip"), ptrFloat(0)
		}
	}

	sourceScore, sourceReasons, sourceConfidence := scoreByRuleMode(sourceRule, f, ticks, now)
	sourcePrediction := toPrediction(sourceScore, sourceRule)
	routedScore := 0
	if sourcePrediction == DirectionUP {
		routedScore = 1
	} else if sourcePrediction == DirectionDOWN {
		routedScore = -1
	}

	confidence := CalculateConfidence(sourceScore)
	if sourceConfidence != nil {
		confidence = *sourceConfidence
	}
	reasons = append(reasons, "session="+sessionName, "source_rule="+sourceRule.Name, fmt.Sprintf("source_score=%d", sourceScore))
	reasons = append(reasons, sourceReasons...)
	return routedScore, reasons, &confidence
}

func scoreFromPrecisionEnsemble(f Features, ticks []marketdata.PriceTick, now time.Time) (int, []string, *float64) {
	type vote struct {
		name       string
		prediction Direction
		score      int
	}

	sourceRules := []Rule{
		BaselineRule(),
		AsymmetricRule(),
		HardVolGuardRule(),
		StateTransitionTrapRule(),
		SessionRouterRule(),
	}
	votes := make([]vote, 0, len(sourceRules))
	upVotes := 0
	downVotes := 0
	hardVolPrediction := DirectionSKIP
	stateTransitionScore := 0

	for _, sourceRule := range sourceRules {
		sourceScore, _, _ := scoreByRuleMode(sourceRule, f, ticks, now)
		sourcePrediction := toPrediction(sourceScore, sourceRule)
		if sourceRule.HardVolatilitySkipAbove > 0 && f.Volatility5m > sourceRule.HardVolatilitySkipAbove {
			sourcePrediction = DirectionSKIP
		}
		votes = append(votes, vote{name: sourceRule.Name, prediction: sourcePrediction, score: sourceScore})
		switch sourcePrediction {
		case DirectionUP:
			upVotes++
		case DirectionDOWN:
			downVotes++
		}
		if sourceRule.Name == HardVolGuardRule().Name {
			hardVolPrediction = sourcePrediction
		}
		if sourceRule.Name == StateTransitionTrapRule().Name {
			stateTransitionScore = sourceScore
		}
	}

	allNegativeMomentum := f.Momentum1m < 0 && f.Momentum3m < 0 && f.Momentum5m < 0
	reasons := []string{
		fmt.Sprintf("ensemble_up_votes=%d", upVotes),
		fmt.Sprintf("ensemble_down_votes=%d", downVotes),
		fmt.Sprintf("hard_vol_vote=%s", hardVolPrediction),
		fmt.Sprintf("state_transition_score=%d", stateTransitionScore),
	}
	for _, v := range votes {
		reasons = append(reasons, fmt.Sprintf("vote_%s=%s:%d", v.name, v.prediction, v.score))
	}

	downSetup := downVotes >= 3 && upVotes == 0 && allNegativeMomentum
	knownHardVolStateTrap := hardVolPrediction == DirectionSKIP && stateTransitionScore == -3
	precisionConfirmed := hardVolPrediction == DirectionDOWN || stateTransitionScore == -4 || !knownHardVolStateTrap
	if downSetup && precisionConfirmed {
		confidence := 0.60 + math.Min(0.12, float64(downVotes-3)*0.04)
		if hardVolPrediction == DirectionDOWN {
			confidence += 0.06
			reasons = append(reasons, "hard_vol_confirms_down")
		}
		if stateTransitionScore <= -4 {
			confidence += 0.06
			reasons = append(reasons, "strong_state_transition_down")
		}
		if confidence > maxConfidenceCap {
			confidence = maxConfidenceCap
		}
		reasons = append(reasons, "precision_down_confirmed", fmt.Sprintf("mode_confidence=%.2f", confidence))
		return -2, reasons, &confidence
	}

	if upVotes > 0 {
		reasons = append(reasons, "precision_up_blocked_by_history")
	}
	if knownHardVolStateTrap {
		reasons = append(reasons, "hard_vol_state_transition_trap_blocked")
	}
	if !allNegativeMomentum {
		reasons = append(reasons, "negative_momentum_not_aligned")
	}
	reasons = append(reasons, "precision_no_trade")
	return 0, reasons, ptrFloat(0)
}

func warsawHour(t time.Time) int {
	location, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		return (t.UTC().Hour() + 2) % 24
	}
	return t.In(location).Hour()
}

func ptrFloat(v float64) *float64 {
	return &v
}

func returnToState(ret float64) int {
	switch {
	case ret <= -0.00035:
		return 0 // strong down
	case ret <= -0.00008:
		return 1 // mild down
	case ret < 0.00008:
		return 2 // flat
	case ret < 0.00035:
		return 3 // mild up
	default:
		return 4 // strong up
	}
}

func directionalImbalance(states []int) int {
	imbalance := 0
	for _, st := range states {
		switch st {
		case 0, 1:
			imbalance--
		case 3, 4:
			imbalance++
		}
	}
	return imbalance
}

func toPrediction(score int, rule Rule) Direction {
	if score >= rule.UPThreshold {
		return DirectionUP
	}
	if score <= rule.DOWNThreshold {
		return DirectionDOWN
	}
	return DirectionSKIP
}

func NormalizeConfig(cfg Config) Config {
	if cfg.PaperEntryAmount <= 0 {
		cfg.PaperEntryAmount = defaultPaperEntryAmount
	}
	if cfg.PaperTargetCoefficient <= 1 {
		cfg.PaperTargetCoefficient = defaultPaperTargetCoefficient
	}
	if cfg.PaperTrailingReversalPct <= 0 {
		cfg.PaperTrailingReversalPct = defaultTrailingReversalPct
	}
	if cfg.ActiveUPThreshold < minAllowedActiveUPThreshold || cfg.ActiveUPThreshold > maxAllowedActiveUPThreshold {
		cfg.ActiveUPThreshold = defaultActiveUPThreshold
	}
	if cfg.ActiveDownThreshold < minAllowedActiveDownThreshold || cfg.ActiveDownThreshold > maxAllowedActiveDownThreshold {
		cfg.ActiveDownThreshold = defaultActiveDownThreshold
	}
	if cfg.ShadowWeightBaseline <= 0 {
		cfg.ShadowWeightBaseline = defaultShadowWeight
	}
	if cfg.ShadowWeightAsymmetric <= 0 {
		cfg.ShadowWeightAsymmetric = defaultShadowWeight
	}
	if cfg.ShadowWeightHardVolGuard <= 0 {
		cfg.ShadowWeightHardVolGuard = defaultShadowWeight
	}
	if cfg.ShadowWeightStateTransition <= 0 {
		cfg.ShadowWeightStateTransition = defaultShadowWeight
	}
	return cfg
}

func ShadowEntryEnabled(cfg Config, strategyName string) bool {
	switch strategyName {
	case "baseline_abs2":
		return cfg.ShadowEntryBaseline
	case "asym_up2_down1":
		return cfg.ShadowEntryAsymmetric
	case "hard_vol_guard_up2_down1":
		return cfg.ShadowEntryHardVolGuard
	case "state_transition_trap_v1":
		return cfg.ShadowEntryStateTransition
	case "session_router_v1":
		return cfg.ShadowEntrySessionRouter
	case "precision_ensemble_v1":
		return cfg.ShadowEntryPrecisionEnsemble
	default:
		return false
	}
}

func ShadowTradeEnabled(cfg Config, strategyName string) bool {
	switch strategyName {
	case "baseline_abs2":
		return cfg.ShadowTradeBaseline
	case "asym_up2_down1":
		return cfg.ShadowTradeAsymmetric
	case "hard_vol_guard_up2_down1":
		return cfg.ShadowTradeHardVolGuard
	case "state_transition_trap_v1":
		return cfg.ShadowTradeStateTransition
	case "session_router_v1":
		return cfg.ShadowTradeSessionRouter
	case "precision_ensemble_v1":
		return cfg.ShadowTradePrecisionEnsemble
	default:
		return false
	}
}

func ActiveRule() Rule {
	return ActiveRuleForConfig(Config{})
}

func ActiveRuleForConfig(cfg Config) Rule {
	n := NormalizeConfig(cfg)
	return Rule{
		Name:                    "hard_vol_guard_up_down_dynamic",
		Mode:                    "momentum",
		UPThreshold:             n.ActiveUPThreshold,
		DOWNThreshold:           n.ActiveDownThreshold,
		HardVolatilitySkipAbove: hardVolatilityThreshold,
	}
}

func AsymmetricRule() Rule {
	return Rule{
		Name:          "asym_up2_down1",
		Mode:          "momentum",
		UPThreshold:   2,
		DOWNThreshold: -1,
	}
}

func HardVolGuardRule() Rule {
	return Rule{
		Name:                    "hard_vol_guard_up2_down1",
		Mode:                    "momentum",
		UPThreshold:             2,
		DOWNThreshold:           -1,
		HardVolatilitySkipAbove: hardVolatilityThreshold,
	}
}

func BaselineRule() Rule {
	return Rule{
		Name:          "baseline_abs2",
		Mode:          "momentum",
		UPThreshold:   2,
		DOWNThreshold: -2,
	}
}

func StateTransitionTrapRule() Rule {
	return Rule{
		Name:          "state_transition_trap_v1",
		Mode:          "state_transition",
		UPThreshold:   1,
		DOWNThreshold: -1,
	}
}

func SessionRouterRule() Rule {
	return Rule{
		Name:          "session_router_v1",
		Mode:          "session_router",
		UPThreshold:   1,
		DOWNThreshold: -1,
	}
}

func PrecisionEnsembleRule() Rule {
	return Rule{
		Name:          "precision_ensemble_v1",
		Mode:          "precision_ensemble",
		UPThreshold:   1,
		DOWNThreshold: -1,
	}
}

func ExperimentRules() []Rule {
	return []Rule{
		BaselineRule(),
		AsymmetricRule(),
		HardVolGuardRule(),
		StateTransitionTrapRule(),
		SessionRouterRule(),
		PrecisionEnsembleRule(),
	}
}

func filterTicks(ticks []marketdata.PriceTick, from, to time.Time) []marketdata.PriceTick {
	filtered := make([]marketdata.PriceTick, 0, len(ticks))
	for _, tick := range ticks {
		if tick.Timestamp.Before(from) || tick.Timestamp.After(to) {
			continue
		}
		filtered = append(filtered, tick)
	}
	sort.Slice(filtered, func(i, j int) bool {
		return filtered[i].Timestamp.Before(filtered[j].Timestamp)
	})
	return filtered
}
