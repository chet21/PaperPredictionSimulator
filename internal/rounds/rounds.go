package rounds

import "time"

type Result string

type Status string

const (
	ResultUP   Result = "UP"
	ResultDOWN Result = "DOWN"
	ResultDRAW Result = "DRAW"

	StatusOpen   Status = "OPEN"
	StatusClosed Status = "CLOSED"
)

type Round struct {
	ID         int64     `json:"id"`
	StartTime  time.Time `json:"start_time"`
	EndTime    time.Time `json:"end_time"`
	OpenPrice  float64   `json:"open_price"`
	ClosePrice float64   `json:"close_price"`
	Result     Result    `json:"result"`
	Status     Status    `json:"status"`
}

func DetermineResult(openPrice, closePrice float64) Result {
	switch {
	case closePrice > openPrice:
		return ResultUP
	case closePrice < openPrice:
		return ResultDOWN
	default:
		return ResultDRAW
	}
}

func RoundWindow(ts time.Time) (start time.Time, end time.Time) {
	utc := ts.UTC()
	start = utc.Truncate(5 * time.Minute)
	end = start.Add(5 * time.Minute)
	return start, end
}
