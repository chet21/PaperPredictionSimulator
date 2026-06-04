package simulator

import (
	"btc-paper-simulator/internal/rounds"
	"btc-paper-simulator/internal/strategy"
)

func CalculatePnL(prediction strategy.Direction, roundResult rounds.Result, amount float64) (pnl float64, wasCorrect *bool) {
	if prediction == strategy.DirectionSKIP {
		return 0, nil
	}

	correct := (prediction == strategy.DirectionUP && roundResult == rounds.ResultUP) ||
		(prediction == strategy.DirectionDOWN && roundResult == rounds.ResultDOWN)

	if roundResult == rounds.ResultDRAW {
		f := false
		return -amount, &f
	}

	if correct {
		t := true
		return amount, &t
	}
	f := false
	return -amount, &f
}
