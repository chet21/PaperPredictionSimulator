package simulator

import (
	"testing"

	"btc-paper-simulator/internal/rounds"
	"btc-paper-simulator/internal/strategy"
)

func TestCalculatePnL(t *testing.T) {
	pnl, correct := CalculatePnL(strategy.DirectionUP, rounds.ResultUP, 10)
	if pnl != 10 || correct == nil || !*correct {
		t.Fatalf("expected +10 true, got %f %+v", pnl, correct)
	}

	pnl, correct = CalculatePnL(strategy.DirectionUP, rounds.ResultDOWN, 10)
	if pnl != -10 || correct == nil || *correct {
		t.Fatalf("expected -10 false, got %f %+v", pnl, correct)
	}

	pnl, correct = CalculatePnL(strategy.DirectionSKIP, rounds.ResultUP, 10)
	if pnl != 0 || correct != nil {
		t.Fatalf("expected 0 nil for skip, got %f %+v", pnl, correct)
	}
}

func TestResolvePaperPolymarketPnL(t *testing.T) {
	shares := 20.0
	cost := 10.0

	payout, pnl := ResolvePaperPolymarketPnL(strategy.DirectionUP, rounds.ResultUP, &shares, &cost)
	if payout == nil || pnl == nil || *payout != 20 || *pnl != 10 {
		t.Fatalf("expected winning payout=20 pnl=10, got payout=%+v pnl=%+v", payout, pnl)
	}

	payout, pnl = ResolvePaperPolymarketPnL(strategy.DirectionUP, rounds.ResultDOWN, &shares, &cost)
	if payout == nil || pnl == nil || *payout != 0 || *pnl != -10 {
		t.Fatalf("expected losing payout=0 pnl=-10, got payout=%+v pnl=%+v", payout, pnl)
	}

	payout, pnl = ResolvePaperPolymarketPnL(strategy.DirectionSKIP, rounds.ResultUP, &shares, &cost)
	if payout == nil || pnl == nil || *payout != 0 || *pnl != 0 {
		t.Fatalf("expected skip payout=0 pnl=0, got payout=%+v pnl=%+v", payout, pnl)
	}
}

func TestResolvePaperPolymarketPnL_UsesEntryOddsEconomics(t *testing.T) {
	stake := 1.0
	entryOdds := 0.25
	shares := stake / entryOdds

	payout, pnl := ResolvePaperPolymarketPnL(strategy.DirectionDOWN, rounds.ResultDOWN, &shares, &stake)
	if payout == nil || pnl == nil || *payout != 4 || *pnl != 3 {
		t.Fatalf("expected $1 stake at 0.25 odds to return payout=4 pnl=3, got payout=%+v pnl=%+v", payout, pnl)
	}
}

func TestPaperCoefficientConversion(t *testing.T) {
	if got := coefficientFromPrice(0.5); got != 2 {
		t.Fatalf("expected 0.50 price to be 2.00 coefficient, got %.4f", got)
	}
	if got := targetPriceForCoefficient(2.1); got < 0.4761 || got > 0.4762 {
		t.Fatalf("expected 2.10 coefficient target price around 0.4762, got %.4f", got)
	}
}

func TestBestCoefficientFromReason(t *testing.T) {
	reason := "trailing_target; target_coefficient=2.10; best_coefficient=2.47; current_coefficient=2.31"
	if got := bestCoefficientFromReason(reason); got != 2.47 {
		t.Fatalf("expected best coefficient 2.47, got %.4f", got)
	}

	if got := bestCoefficientFromReason("waiting_target_coefficient; current_coefficient=1.90"); got != 0 {
		t.Fatalf("expected missing best coefficient to be 0, got %.4f", got)
	}
}
