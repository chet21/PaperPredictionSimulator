package analytics

import (
	"encoding/json"
	"math"
	"sort"
	"strings"

	"btc-paper-simulator/internal/rounds"
	"btc-paper-simulator/internal/storage"
	"btc-paper-simulator/internal/strategy"
)

type ConfidenceBucket struct {
	Label    string  `json:"label"`
	Total    int     `json:"total"`
	Wins     int     `json:"wins"`
	Accuracy float64 `json:"accuracy"`
}

type Summary struct {
	TotalPredictions           int                `json:"total_predictions"`
	WinRate                    float64            `json:"win_rate"`
	VirtualBalance             float64            `json:"virtual_balance"`
	MaxDrawdown                float64            `json:"max_drawdown"`
	LongestWinStreak           int                `json:"longest_win_streak"`
	LongestLossStreak          int                `json:"longest_loss_streak"`
	UPAccuracy                 float64            `json:"up_accuracy"`
	DOWNAccuracy               float64            `json:"down_accuracy"`
	AccuracyByConfidenceBucket []ConfidenceBucket `json:"accuracy_by_confidence_bucket"`
}

type ScoreDiagnostics struct {
	Score   int     `json:"score"`
	Total   int     `json:"total"`
	Wins    int     `json:"wins"`
	Losses  int     `json:"losses"`
	WinRate float64 `json:"win_rate"`
}

type DirectionDiagnostics struct {
	Direction string  `json:"direction"`
	Total     int     `json:"total"`
	Wins      int     `json:"wins"`
	Losses    int     `json:"losses"`
	WinRate   float64 `json:"win_rate"`
}

type VolatilityDiagnostics struct {
	Bucket  string  `json:"bucket"`
	Total   int     `json:"total"`
	Wins    int     `json:"wins"`
	Losses  int     `json:"losses"`
	WinRate float64 `json:"win_rate"`
}

type CountDiagnostics struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

type Diagnostics struct {
	TotalPredictions         int                     `json:"total_predictions"`
	TotalSkips               int                     `json:"total_skips"`
	TotalDirectionalResolved int                     `json:"total_directional_resolved"`
	TotalDirectionalOpen     int                     `json:"total_directional_open"`
	ByScore                  []ScoreDiagnostics      `json:"by_score"`
	ByDirection              []DirectionDiagnostics  `json:"by_direction"`
	ByVolatility             []VolatilityDiagnostics `json:"by_volatility"`
	MistakeCategories        []CountDiagnostics      `json:"mistake_categories"`
	FailureReasonTags        []CountDiagnostics      `json:"failure_reason_tags"`
}

func BuildSummary(predictions []storage.Prediction, startBalance float64) Summary {
	buckets := map[string]*ConfidenceBucket{
		"0.00-0.33": {Label: "0.00-0.33"},
		"0.34-0.66": {Label: "0.34-0.66"},
		"0.67-1.00": {Label: "0.67-1.00"},
	}

	var (
		total       int
		wins        int
		upTotal     int
		upWins      int
		downTotal   int
		downWins    int
		balance     = startBalance
		highWater   = startBalance
		maxDrawdown float64

		winStreak         int
		lossStreak        int
		longestWinStreak  int
		longestLossStreak int
	)

	for _, p := range predictions {
		if p.Prediction == strategy.DirectionSKIP {
			continue
		}
		if p.WasCorrect == nil {
			continue
		}
		total++
		balance += p.PnL
		if balance > highWater {
			highWater = balance
		}
		drawdown := highWater - balance
		if drawdown > maxDrawdown {
			maxDrawdown = drawdown
		}

		isWin := *p.WasCorrect
		if isWin {
			wins++
			winStreak++
			lossStreak = 0
			if winStreak > longestWinStreak {
				longestWinStreak = winStreak
			}
		} else {
			lossStreak++
			winStreak = 0
			if lossStreak > longestLossStreak {
				longestLossStreak = lossStreak
			}
		}

		switch p.Prediction {
		case strategy.DirectionUP:
			upTotal++
			if isWin {
				upWins++
			}
		case strategy.DirectionDOWN:
			downTotal++
			if isWin {
				downWins++
			}
		}

		bucket := resolveBucket(p.Confidence)
		buckets[bucket].Total++
		if isWin {
			buckets[bucket].Wins++
		}
	}

	resultBuckets := []ConfidenceBucket{
		*buckets["0.00-0.33"],
		*buckets["0.34-0.66"],
		*buckets["0.67-1.00"],
	}
	for i := range resultBuckets {
		if resultBuckets[i].Total > 0 {
			resultBuckets[i].Accuracy = float64(resultBuckets[i].Wins) / float64(resultBuckets[i].Total)
		}
	}

	summary := Summary{
		TotalPredictions:           total,
		VirtualBalance:             balance,
		MaxDrawdown:                maxDrawdown,
		LongestWinStreak:           longestWinStreak,
		LongestLossStreak:          longestLossStreak,
		AccuracyByConfidenceBucket: resultBuckets,
	}
	if total > 0 {
		summary.WinRate = float64(wins) / float64(total)
	}
	if upTotal > 0 {
		summary.UPAccuracy = float64(upWins) / float64(upTotal)
	}
	if downTotal > 0 {
		summary.DOWNAccuracy = float64(downWins) / float64(downTotal)
	}
	return summary
}

func BuildDiagnostics(predictions []storage.Prediction, reviews []storage.MistakeReview) Diagnostics {
	type counters struct {
		total int
		wins  int
	}

	result := Diagnostics{
		TotalPredictions: len(predictions),
	}

	scoreCounters := map[int]*counters{}
	directionCounters := map[string]*counters{
		string(strategy.DirectionUP):   {},
		string(strategy.DirectionDOWN): {},
	}
	volatilityCounters := map[string]*counters{
		"0.00000-0.00004": {},
		"0.00004-0.00008": {},
		">0.00008":        {},
		"unknown":         {},
	}
	mistakeCategoryCounts := map[string]int{}
	failureReasonCounts := map[string]int{}

	for _, review := range reviews {
		mistakeCategoryCounts[review.Category]++
	}

	for _, p := range predictions {
		if p.Prediction == strategy.DirectionSKIP {
			result.TotalSkips++
			continue
		}
		if p.WasCorrect == nil {
			result.TotalDirectionalOpen++
			continue
		}

		result.TotalDirectionalResolved++
		isWin := *p.WasCorrect

		if _, ok := scoreCounters[p.Score]; !ok {
			scoreCounters[p.Score] = &counters{}
		}
		scoreCounters[p.Score].total++
		if isWin {
			scoreCounters[p.Score].wins++
		}

		directionKey := string(p.Prediction)
		if _, ok := directionCounters[directionKey]; !ok {
			directionCounters[directionKey] = &counters{}
		}
		directionCounters[directionKey].total++
		if isWin {
			directionCounters[directionKey].wins++
		}

		volBucket := "unknown"
		features := strategy.Features{}
		if err := json.Unmarshal([]byte(p.FeaturesJSON), &features); err == nil {
			volBucket = resolveVolatilityBucket(features.Volatility5m)
		}
		volatilityCounters[volBucket].total++
		if isWin {
			volatilityCounters[volBucket].wins++
		}

		if !isWin {
			for _, tag := range extractReasonTags(p.Reason) {
				failureReasonCounts[tag]++
			}
		}
	}

	scoreKeys := make([]int, 0, len(scoreCounters))
	for score := range scoreCounters {
		scoreKeys = append(scoreKeys, score)
	}
	sort.Ints(scoreKeys)
	result.ByScore = make([]ScoreDiagnostics, 0, len(scoreKeys))
	for _, score := range scoreKeys {
		c := scoreCounters[score]
		losses := c.total - c.wins
		winRate := 0.0
		if c.total > 0 {
			winRate = float64(c.wins) / float64(c.total)
		}
		result.ByScore = append(result.ByScore, ScoreDiagnostics{
			Score:   score,
			Total:   c.total,
			Wins:    c.wins,
			Losses:  losses,
			WinRate: winRate,
		})
	}

	directionOrder := []string{string(strategy.DirectionUP), string(strategy.DirectionDOWN)}
	for _, direction := range directionOrder {
		c := directionCounters[direction]
		losses := c.total - c.wins
		winRate := 0.0
		if c.total > 0 {
			winRate = float64(c.wins) / float64(c.total)
		}
		result.ByDirection = append(result.ByDirection, DirectionDiagnostics{
			Direction: direction,
			Total:     c.total,
			Wins:      c.wins,
			Losses:    losses,
			WinRate:   winRate,
		})
	}

	volOrder := []string{"0.00000-0.00004", "0.00004-0.00008", ">0.00008", "unknown"}
	for _, bucket := range volOrder {
		c := volatilityCounters[bucket]
		losses := c.total - c.wins
		winRate := 0.0
		if c.total > 0 {
			winRate = float64(c.wins) / float64(c.total)
		}
		result.ByVolatility = append(result.ByVolatility, VolatilityDiagnostics{
			Bucket:  bucket,
			Total:   c.total,
			Wins:    c.wins,
			Losses:  losses,
			WinRate: winRate,
		})
	}

	result.MistakeCategories = mapToSortedCounts(mistakeCategoryCounts)
	result.FailureReasonTags = mapToSortedCounts(failureReasonCounts)

	return result
}

func resolveBucket(confidence float64) string {
	switch {
	case confidence <= 0.33:
		return "0.00-0.33"
	case confidence <= 0.66:
		return "0.34-0.66"
	default:
		return "0.67-1.00"
	}
}

func ClassifyMistake(prediction storage.Prediction, result rounds.Result) (category string, notes string) {
	features := strategy.Features{}
	_ = json.Unmarshal([]byte(prediction.FeaturesJSON), &features)

	if prediction.Confidence >= 0.9 {
		return "overconfidence", "High confidence prediction failed"
	}
	if features.Volatility5m > 0.00008 {
		return "high_volatility_noise", "Market volatility likely caused noise"
	}

	nearFlat := math.Abs(features.Momentum1m) < 0.0003 && math.Abs(features.Momentum3m) < 0.0003 && math.Abs(features.Momentum5m) < 0.0003
	if nearFlat {
		return "sideways_market", "Momentum was flat across windows"
	}

	if features.Momentum1m*features.Momentum5m < 0 {
		return "late_reversal", "Short-term momentum reversed against longer trend"
	}

	if (prediction.Prediction == strategy.DirectionUP && result == rounds.ResultDOWN) ||
		(prediction.Prediction == strategy.DirectionDOWN && result == rounds.ResultUP) {
		return "false_momentum", "Momentum signal did not continue"
	}

	return "false_momentum", "Default classification for failed directional prediction"
}

func resolveVolatilityBucket(volatility float64) string {
	switch {
	case volatility < 0.00004:
		return "0.00000-0.00004"
	case volatility <= 0.00008:
		return "0.00004-0.00008"
	default:
		return ">0.00008"
	}
}

func extractReasonTags(reason string) []string {
	raw := strings.Split(reason, ";")
	tags := make([]string, 0, len(raw))
	for _, entry := range raw {
		tag := strings.TrimSpace(entry)
		if tag == "" || strings.HasPrefix(tag, "raw_score=") {
			continue
		}
		tags = append(tags, tag)
	}
	return tags
}

func mapToSortedCounts(values map[string]int) []CountDiagnostics {
	items := make([]CountDiagnostics, 0, len(values))
	for label, count := range values {
		items = append(items, CountDiagnostics{
			Label: label,
			Count: count,
		})
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Count == items[j].Count {
			return items[i].Label < items[j].Label
		}
		return items[i].Count > items[j].Count
	})
	return items
}
