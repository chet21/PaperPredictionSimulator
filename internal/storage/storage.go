package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"btc-paper-simulator/internal/marketdata"
	"btc-paper-simulator/internal/rounds"
	"btc-paper-simulator/internal/strategy"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

type Prediction struct {
	ID                       int64              `json:"id"`
	RoundID                  int64              `json:"round_id"`
	CreatedAt                time.Time          `json:"created_at"`
	Prediction               strategy.Direction `json:"prediction"`
	Confidence               float64            `json:"confidence"`
	Score                    int                `json:"score"`
	VirtualAmount            float64            `json:"virtual_amount"`
	PnL                      float64            `json:"pnl"`
	WasCorrect               *bool              `json:"was_correct"`
	FeaturesJSON             string             `json:"features_json"`
	Reason                   string             `json:"reason"`
	PaperMarketSlug          string             `json:"paper_market_slug"`
	PaperFillStatus          string             `json:"paper_fill_status"`
	PaperEntryPrice          *float64           `json:"paper_entry_price"`
	PaperEffectiveEntryPrice *float64           `json:"paper_effective_entry_price"`
	PaperShares              *float64           `json:"paper_shares"`
	PaperCost                *float64           `json:"paper_cost"`
	PaperPayout              *float64           `json:"paper_payout"`
	PaperPnL                 *float64           `json:"paper_pnl"`
	PaperReason              string             `json:"paper_reason"`
}

type MistakeReview struct {
	ID           int64     `json:"id"`
	PredictionID int64     `json:"prediction_id"`
	RoundID      int64     `json:"round_id"`
	Category     string    `json:"category"`
	Notes        string    `json:"notes"`
	CreatedAt    time.Time `json:"created_at"`
}

type StrategyExperiment struct {
	ID                       int64              `json:"id"`
	RoundID                  int64              `json:"round_id"`
	CreatedAt                time.Time          `json:"created_at"`
	StrategyName             string             `json:"strategy_name"`
	Prediction               strategy.Direction `json:"prediction"`
	Confidence               float64            `json:"confidence"`
	Score                    int                `json:"score"`
	FeaturesJSON             string             `json:"features_json"`
	Reason                   string             `json:"reason"`
	ActualResult             rounds.Result      `json:"actual_result"`
	PnL                      float64            `json:"pnl"`
	WasCorrect               *bool              `json:"was_correct"`
	PaperMarketSlug          string             `json:"paper_market_slug"`
	PaperFillStatus          string             `json:"paper_fill_status"`
	PaperEntryPrice          *float64           `json:"paper_entry_price"`
	PaperEffectiveEntryPrice *float64           `json:"paper_effective_entry_price"`
	PaperShares              *float64           `json:"paper_shares"`
	PaperCost                *float64           `json:"paper_cost"`
	PaperPayout              *float64           `json:"paper_payout"`
	PaperPnL                 *float64           `json:"paper_pnl"`
	PaperReason              string             `json:"paper_reason"`
}

type AutoLearnEvent struct {
	ID                       int64     `json:"id"`
	CreatedAt                time.Time `json:"created_at"`
	Reason                   string    `json:"reason"`
	BaselineTrades           int       `json:"baseline_trades"`
	BaselineWinRate          float64   `json:"baseline_win_rate"`
	EvalWindow               int       `json:"eval_window"`
	OldMinConfidence         float64   `json:"old_min_confidence"`
	NewMinConfidence         float64   `json:"new_min_confidence"`
	OldActiveUPThreshold     int       `json:"old_active_up_threshold"`
	NewActiveUPThreshold     int       `json:"new_active_up_threshold"`
	OldActiveDownThreshold   int       `json:"old_active_down_threshold"`
	NewActiveDownThreshold   int       `json:"new_active_down_threshold"`
	OldWeightBaseline        float64   `json:"old_weight_baseline"`
	NewWeightBaseline        float64   `json:"new_weight_baseline"`
	OldWeightAsymmetric      float64   `json:"old_weight_asymmetric"`
	NewWeightAsymmetric      float64   `json:"new_weight_asymmetric"`
	OldWeightHardVolGuard    float64   `json:"old_weight_hard_vol_guard"`
	NewWeightHardVolGuard    float64   `json:"new_weight_hard_vol_guard"`
	OldWeightStateTransition float64   `json:"old_weight_state_transition"`
	NewWeightStateTransition float64   `json:"new_weight_state_transition"`
	PostTrades               int       `json:"post_trades"`
	PostWinRate              float64   `json:"post_win_rate"`
	Outcome                  string    `json:"outcome"`
	OutcomeWinRateDelta      float64   `json:"outcome_win_rate_delta"`
}

type TradeExecution struct {
	ID           int64              `json:"id"`
	PredictionID int64              `json:"prediction_id"`
	ExperimentID *int64             `json:"experiment_id,omitempty"`
	RoundID      int64              `json:"round_id"`
	CreatedAt    time.Time          `json:"created_at"`
	Source       string             `json:"source"`
	StrategyName string             `json:"strategy_name"`
	Mode         string             `json:"mode"`
	Status       string             `json:"status"`
	MarketSlug   string             `json:"market_slug"`
	TokenID      string             `json:"token_id"`
	Prediction   strategy.Direction `json:"prediction"`
	Side         string             `json:"side"`
	OrderType    string             `json:"order_type"`
	Amount       float64            `json:"amount"`
	MaxPrice     *float64           `json:"max_price"`
	Confidence   float64            `json:"confidence"`
	Reason       string             `json:"reason"`
	RequestJSON  string             `json:"request_json"`
	ResponseJSON string             `json:"response_json"`
	Error        string             `json:"error"`
}

type ExecutionSettings struct {
	Mode      string    `json:"mode"`
	UpdatedAt time.Time `json:"updated_at"`
}

func New(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=3000;",
	} {
		if _, err := db.Exec(pragma); err != nil {
			return nil, err
		}
	}

	store := &Store{db: db}
	if err := store.initSchema(); err != nil {
		return nil, err
	}
	if err := store.quickCheck(); err != nil {
		return nil, err
	}

	return store, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) initSchema() error {
	schema := `
CREATE TABLE IF NOT EXISTS price_ticks (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  timestamp TEXT NOT NULL,
  price REAL NOT NULL,
  source TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS rounds (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  start_time TEXT NOT NULL,
  end_time TEXT NOT NULL,
  open_price REAL NOT NULL,
  close_price REAL NOT NULL,
  result TEXT,
  status TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS predictions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  round_id INTEGER NOT NULL,
  created_at TEXT NOT NULL,
  prediction TEXT NOT NULL,
  confidence REAL NOT NULL,
  score INTEGER NOT NULL,
  virtual_amount REAL NOT NULL,
  pnl REAL NOT NULL DEFAULT 0,
  was_correct INTEGER,
  features_json TEXT NOT NULL,
  reason TEXT NOT NULL,
  paper_market_slug TEXT,
  paper_fill_status TEXT,
  paper_entry_price REAL,
  paper_effective_entry_price REAL,
  paper_shares REAL,
  paper_cost REAL,
  paper_payout REAL,
  paper_pnl REAL,
  paper_reason TEXT,
  FOREIGN KEY (round_id) REFERENCES rounds(id)
);

CREATE TABLE IF NOT EXISTS mistake_reviews (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  prediction_id INTEGER NOT NULL,
  round_id INTEGER NOT NULL,
  category TEXT NOT NULL,
  notes TEXT NOT NULL,
  created_at TEXT NOT NULL,
  FOREIGN KEY (prediction_id) REFERENCES predictions(id),
  FOREIGN KEY (round_id) REFERENCES rounds(id)
);

CREATE TABLE IF NOT EXISTS strategy_configs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  min_confidence REAL NOT NULL,
  virtual_amount REAL NOT NULL,
  paper_entry_amount REAL NOT NULL DEFAULT 1,
  paper_wait_for_target_coefficient INTEGER NOT NULL DEFAULT 0,
  paper_target_coefficient REAL NOT NULL DEFAULT 2.1,
  paper_trail_after_target INTEGER NOT NULL DEFAULT 0,
  paper_trailing_reversal_pct REAL NOT NULL DEFAULT 3,
  active_up_threshold INTEGER NOT NULL DEFAULT 2,
  active_down_threshold INTEGER NOT NULL DEFAULT -1,
  shadow_weight_baseline REAL NOT NULL DEFAULT 1,
  shadow_weight_asymmetric REAL NOT NULL DEFAULT 1,
  shadow_weight_hard_vol_guard REAL NOT NULL DEFAULT 1,
  shadow_weight_state_transition REAL NOT NULL DEFAULT 1,
  shadow_entry_baseline INTEGER NOT NULL DEFAULT 0,
  shadow_entry_asymmetric INTEGER NOT NULL DEFAULT 0,
  shadow_entry_hard_vol_guard INTEGER NOT NULL DEFAULT 0,
  shadow_entry_state_transition INTEGER NOT NULL DEFAULT 0,
  shadow_entry_session_router INTEGER NOT NULL DEFAULT 0,
  shadow_entry_precision_ensemble INTEGER NOT NULL DEFAULT 0,
  shadow_trade_baseline INTEGER NOT NULL DEFAULT 0,
  shadow_trade_asymmetric INTEGER NOT NULL DEFAULT 0,
  shadow_trade_hard_vol_guard INTEGER NOT NULL DEFAULT 0,
  shadow_trade_state_transition INTEGER NOT NULL DEFAULT 0,
  shadow_trade_session_router INTEGER NOT NULL DEFAULT 0,
  shadow_trade_precision_ensemble INTEGER NOT NULL DEFAULT 0,
  updated_at TEXT NOT NULL,
  is_active INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS strategy_experiments (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  round_id INTEGER NOT NULL,
  created_at TEXT NOT NULL,
  strategy_name TEXT NOT NULL,
  prediction TEXT NOT NULL,
  confidence REAL NOT NULL,
  score INTEGER NOT NULL,
  features_json TEXT NOT NULL,
  reason TEXT NOT NULL,
  actual_result TEXT,
  pnl REAL NOT NULL DEFAULT 0,
  was_correct INTEGER,
  paper_market_slug TEXT,
  paper_fill_status TEXT,
  paper_entry_price REAL,
  paper_effective_entry_price REAL,
  paper_shares REAL,
  paper_cost REAL,
  paper_payout REAL,
  paper_pnl REAL,
  paper_reason TEXT,
  FOREIGN KEY (round_id) REFERENCES rounds(id)
);

CREATE TABLE IF NOT EXISTS autolearn_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  created_at TEXT NOT NULL,
  reason TEXT NOT NULL,
  baseline_trades INTEGER NOT NULL,
  baseline_win_rate REAL NOT NULL,
  eval_window INTEGER NOT NULL,
  old_min_confidence REAL NOT NULL,
  new_min_confidence REAL NOT NULL,
  old_active_up_threshold INTEGER NOT NULL,
  new_active_up_threshold INTEGER NOT NULL,
  old_active_down_threshold INTEGER NOT NULL,
  new_active_down_threshold INTEGER NOT NULL,
  old_weight_baseline REAL NOT NULL,
  new_weight_baseline REAL NOT NULL,
  old_weight_asymmetric REAL NOT NULL,
  new_weight_asymmetric REAL NOT NULL,
  old_weight_hard_vol_guard REAL NOT NULL,
  new_weight_hard_vol_guard REAL NOT NULL,
  old_weight_state_transition REAL NOT NULL,
  new_weight_state_transition REAL NOT NULL
);

CREATE TABLE IF NOT EXISTS trade_executions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  prediction_id INTEGER NOT NULL,
  experiment_id INTEGER,
  round_id INTEGER NOT NULL,
  created_at TEXT NOT NULL,
  source TEXT NOT NULL DEFAULT 'active',
  strategy_name TEXT NOT NULL DEFAULT 'active',
  mode TEXT NOT NULL,
  status TEXT NOT NULL,
  market_slug TEXT,
  token_id TEXT,
  prediction TEXT NOT NULL,
  side TEXT NOT NULL,
  order_type TEXT NOT NULL,
  amount REAL NOT NULL,
  max_price REAL,
  confidence REAL NOT NULL,
  reason TEXT NOT NULL,
  request_json TEXT,
  response_json TEXT,
  error TEXT,
  FOREIGN KEY (prediction_id) REFERENCES predictions(id),
  FOREIGN KEY (experiment_id) REFERENCES strategy_experiments(id),
  FOREIGN KEY (round_id) REFERENCES rounds(id)
);

CREATE TABLE IF NOT EXISTS execution_settings (
  id INTEGER PRIMARY KEY CHECK (id=1),
  mode TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_price_ticks_timestamp ON price_ticks(timestamp);
CREATE INDEX IF NOT EXISTS idx_rounds_status_id ON rounds(status, id);
CREATE INDEX IF NOT EXISTS idx_predictions_round_id ON predictions(round_id);
CREATE INDEX IF NOT EXISTS idx_predictions_was_correct_id ON predictions(was_correct, id);
CREATE INDEX IF NOT EXISTS idx_predictions_prediction_score ON predictions(prediction, score);
CREATE INDEX IF NOT EXISTS idx_mistake_reviews_round_id ON mistake_reviews(round_id);
CREATE INDEX IF NOT EXISTS idx_strategy_configs_active_id ON strategy_configs(is_active, id);
CREATE INDEX IF NOT EXISTS idx_strategy_experiments_round_id ON strategy_experiments(round_id, id);
CREATE INDEX IF NOT EXISTS idx_strategy_experiments_strategy_name ON strategy_experiments(strategy_name, was_correct);
CREATE INDEX IF NOT EXISTS idx_autolearn_events_created_at ON autolearn_events(created_at, id);
CREATE INDEX IF NOT EXISTS idx_trade_executions_created_at ON trade_executions(created_at, id);
CREATE INDEX IF NOT EXISTS idx_trade_executions_prediction_id ON trade_executions(prediction_id);
`

	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	if err := s.ensureStrategyConfigColumns(); err != nil {
		return err
	}
	if err := s.ensurePredictionPaperColumns(); err != nil {
		return err
	}
	if err := s.ensureStrategyExperimentPaperColumns(); err != nil {
		return err
	}
	if err := s.ensureTradeExecutionColumns(); err != nil {
		return err
	}
	if err := s.ensureExecutionSettings(); err != nil {
		return err
	}

	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM strategy_configs WHERE is_active=1`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		_, err := s.db.Exec(
			`INSERT INTO strategy_configs(
				min_confidence,
				virtual_amount,
				paper_entry_amount,
				paper_wait_for_target_coefficient,
				paper_target_coefficient,
				paper_trail_after_target,
				paper_trailing_reversal_pct,
				active_up_threshold,
				active_down_threshold,
				shadow_weight_baseline,
				shadow_weight_asymmetric,
				shadow_weight_hard_vol_guard,
				shadow_weight_state_transition,
				shadow_entry_baseline,
				shadow_entry_asymmetric,
				shadow_entry_hard_vol_guard,
				shadow_entry_state_transition,
				shadow_entry_session_router,
				shadow_entry_precision_ensemble,
				shadow_trade_baseline,
				shadow_trade_asymmetric,
				shadow_trade_hard_vol_guard,
				shadow_trade_state_transition,
				shadow_trade_session_router,
				shadow_trade_precision_ensemble,
				updated_at,
				is_active
			) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)`,
			0.4,
			10,
			1,
			0,
			2.1,
			0,
			3.0,
			2,
			-1,
			1.0,
			1.0,
			1.0,
			1.0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			nowString(),
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) InsertTick(ctx context.Context, tick marketdata.PriceTick) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO price_ticks(timestamp, price, source) VALUES(?,?,?)`,
		tick.Timestamp.UTC().Format(time.RFC3339Nano),
		tick.Price,
		tick.Source,
	)
	return err
}

func (s *Store) GetLatestTick(ctx context.Context) (*marketdata.PriceTick, error) {
	row := s.db.QueryRowContext(ctx, `SELECT timestamp, price, source FROM price_ticks ORDER BY id DESC LIMIT 1`)
	var ts string
	var tick marketdata.PriceTick
	if err := row.Scan(&ts, &tick.Price, &tick.Source); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	parsed, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return nil, err
	}
	tick.Timestamp = parsed
	return &tick, nil
}

func (s *Store) GetTicksSince(ctx context.Context, since time.Time, limit int) ([]marketdata.PriceTick, error) {
	if limit <= 0 {
		limit = 1000
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT timestamp, price, source FROM price_ticks WHERE timestamp >= ? ORDER BY timestamp ASC LIMIT ?`,
		since.UTC().Format(time.RFC3339Nano),
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]marketdata.PriceTick, 0)
	for rows.Next() {
		var ts string
		var t marketdata.PriceTick
		if err := rows.Scan(&ts, &t.Price, &t.Source); err != nil {
			return nil, err
		}
		parsed, err := time.Parse(time.RFC3339Nano, ts)
		if err != nil {
			return nil, err
		}
		t.Timestamp = parsed
		result = append(result, t)
	}
	return result, rows.Err()
}

func (s *Store) GetCurrentRound(ctx context.Context) (*rounds.Round, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, start_time, end_time, open_price, close_price, result, status FROM rounds WHERE status=? ORDER BY id DESC LIMIT 1`, rounds.StatusOpen)
	return scanRound(row)
}

func (s *Store) CreateRound(ctx context.Context, start, end time.Time, price float64) (*rounds.Round, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO rounds(start_time, end_time, open_price, close_price, result, status) VALUES(?,?,?,?,?,?)`,
		start.UTC().Format(time.RFC3339Nano),
		end.UTC().Format(time.RFC3339Nano),
		price,
		price,
		nil,
		rounds.StatusOpen,
	)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &rounds.Round{ID: id, StartTime: start.UTC(), EndTime: end.UTC(), OpenPrice: price, ClosePrice: price, Status: rounds.StatusOpen}, nil
}

func (s *Store) UpdateRoundClosePrice(ctx context.Context, roundID int64, closePrice float64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE rounds SET close_price=? WHERE id=?`, closePrice, roundID)
	return err
}

func (s *Store) CloseRound(ctx context.Context, roundID int64, closePrice float64) (*rounds.Round, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, start_time, end_time, open_price, close_price, result, status FROM rounds WHERE id=?`, roundID)
	round, err := scanRound(row)
	if err != nil {
		return nil, err
	}

	result := rounds.DetermineResult(round.OpenPrice, closePrice)
	_, err = s.db.ExecContext(ctx,
		`UPDATE rounds SET close_price=?, result=?, status=? WHERE id=?`,
		closePrice,
		string(result),
		rounds.StatusClosed,
		roundID,
	)
	if err != nil {
		return nil, err
	}

	round.ClosePrice = closePrice
	round.Result = result
	round.Status = rounds.StatusClosed
	return round, nil
}

func (s *Store) ListRounds(ctx context.Context, limit int) ([]rounds.Round, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, start_time, end_time, open_price, close_price, result, status FROM rounds ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]rounds.Round, 0)
	for rows.Next() {
		r, err := scanRound(rows)
		if err != nil {
			return nil, err
		}
		if r != nil {
			result = append(result, *r)
		}
	}
	return result, rows.Err()
}

func (s *Store) CreatePrediction(ctx context.Context, p Prediction) (*Prediction, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO predictions(
			round_id,
			created_at,
			prediction,
			confidence,
			score,
			virtual_amount,
			pnl,
			was_correct,
			features_json,
			reason,
			paper_market_slug,
			paper_fill_status,
			paper_entry_price,
			paper_effective_entry_price,
			paper_shares,
			paper_cost,
			paper_payout,
			paper_pnl,
			paper_reason
		) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		p.RoundID,
		p.CreatedAt.UTC().Format(time.RFC3339Nano),
		string(p.Prediction),
		p.Confidence,
		p.Score,
		p.VirtualAmount,
		p.PnL,
		nil,
		p.FeaturesJSON,
		p.Reason,
		nullString(p.PaperMarketSlug),
		nullString(p.PaperFillStatus),
		nullableFloat(p.PaperEntryPrice),
		nullableFloat(p.PaperEffectiveEntryPrice),
		nullableFloat(p.PaperShares),
		nullableFloat(p.PaperCost),
		nullableFloat(p.PaperPayout),
		nullableFloat(p.PaperPnL),
		nullString(p.PaperReason),
	)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	p.ID = id
	return &p, nil
}

func (s *Store) GetPredictionByRoundID(ctx context.Context, roundID int64) (*Prediction, error) {
	row := s.db.QueryRowContext(ctx,
		predictionSelectSQL()+`
		 FROM predictions WHERE round_id=? LIMIT 1`,
		roundID,
	)
	return scanPrediction(row)
}

func (s *Store) ResolvePrediction(ctx context.Context, predictionID int64, pnl float64, wasCorrect *bool) error {
	var wasCorrectValue any
	if wasCorrect != nil {
		if *wasCorrect {
			wasCorrectValue = 1
		} else {
			wasCorrectValue = 0
		}
	}
	_, err := s.db.ExecContext(ctx, `UPDATE predictions SET pnl=?, was_correct=? WHERE id=?`, pnl, wasCorrectValue, predictionID)
	return err
}

func (s *Store) ResolvePredictionPaper(ctx context.Context, predictionID int64, payout *float64, pnl *float64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE predictions SET paper_payout=?, paper_pnl=? WHERE id=?`,
		nullableFloat(payout),
		nullableFloat(pnl),
		predictionID,
	)
	return err
}

func (s *Store) UpdatePredictionPaperEntry(ctx context.Context, predictionID int64, p Prediction) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE predictions
		 SET paper_market_slug=?,
		     paper_fill_status=?,
		     paper_entry_price=?,
		     paper_effective_entry_price=?,
		     paper_shares=?,
		     paper_cost=?,
		     paper_reason=?
		 WHERE id=?`,
		nullString(p.PaperMarketSlug),
		nullString(p.PaperFillStatus),
		nullableFloat(p.PaperEntryPrice),
		nullableFloat(p.PaperEffectiveEntryPrice),
		nullableFloat(p.PaperShares),
		nullableFloat(p.PaperCost),
		nullString(p.PaperReason),
		predictionID,
	)
	return err
}

func (s *Store) ListPredictions(ctx context.Context, limit int) ([]Prediction, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		predictionSelectSQL()+`
		 FROM predictions ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]Prediction, 0)
	for rows.Next() {
		p, err := scanPrediction(rows)
		if err != nil {
			return nil, err
		}
		if p != nil {
			result = append(result, *p)
		}
	}
	return result, rows.Err()
}

func (s *Store) ListAllPredictions(ctx context.Context) ([]Prediction, error) {
	rows, err := s.db.QueryContext(ctx,
		predictionSelectSQL()+`
		 FROM predictions ORDER BY id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]Prediction, 0)
	for rows.Next() {
		p, err := scanPrediction(rows)
		if err != nil {
			return nil, err
		}
		if p != nil {
			result = append(result, *p)
		}
	}
	return result, rows.Err()
}

func (s *Store) ListResolvedPredictions(ctx context.Context) ([]Prediction, error) {
	rows, err := s.db.QueryContext(ctx,
		predictionSelectSQL()+`
		 FROM predictions WHERE was_correct IS NOT NULL ORDER BY id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]Prediction, 0)
	for rows.Next() {
		p, err := scanPrediction(rows)
		if err != nil {
			return nil, err
		}
		if p != nil {
			result = append(result, *p)
		}
	}
	return result, rows.Err()
}

func (s *Store) CreateTradeExecution(ctx context.Context, e TradeExecution) (*TradeExecution, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO trade_executions(
			prediction_id,
			experiment_id,
			round_id,
			created_at,
			source,
			strategy_name,
			mode,
			status,
			market_slug,
			token_id,
			prediction,
			side,
			order_type,
			amount,
			max_price,
			confidence,
			reason,
			request_json,
			response_json,
			error
		) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		e.PredictionID,
		nullableInt64(e.ExperimentID),
		e.RoundID,
		e.CreatedAt.UTC().Format(time.RFC3339Nano),
		defaultString(e.Source, "active"),
		defaultString(e.StrategyName, "active"),
		e.Mode,
		e.Status,
		nullString(e.MarketSlug),
		nullString(e.TokenID),
		string(e.Prediction),
		e.Side,
		e.OrderType,
		e.Amount,
		nullableFloat(e.MaxPrice),
		e.Confidence,
		e.Reason,
		nullString(e.RequestJSON),
		nullString(e.ResponseJSON),
		nullString(e.Error),
	)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	e.ID = id
	return &e, nil
}

func (s *Store) ListTradeExecutions(ctx context.Context, limit int) ([]TradeExecution, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		tradeExecutionSelectSQL()+`
		 FROM trade_executions ORDER BY id DESC LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]TradeExecution, 0)
	for rows.Next() {
		item, err := scanTradeExecution(rows)
		if err != nil {
			return nil, err
		}
		if item != nil {
			result = append(result, *item)
		}
	}
	return result, rows.Err()
}

func (s *Store) GetExecutionSettings(ctx context.Context) (ExecutionSettings, error) {
	row := s.db.QueryRowContext(ctx, `SELECT mode, updated_at FROM execution_settings WHERE id=1`)
	var (
		settings  ExecutionSettings
		updatedAt string
	)
	if err := row.Scan(&settings.Mode, &updatedAt); err != nil {
		return settings, err
	}
	parsed, err := time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return settings, err
	}
	settings.UpdatedAt = parsed
	return settings, nil
}

func (s *Store) UpdateExecutionSettings(ctx context.Context, settings ExecutionSettings) (ExecutionSettings, error) {
	mode := normalizeExecutionMode(settings.Mode)
	if mode == "" {
		return settings, fmt.Errorf("invalid execution mode %q", settings.Mode)
	}
	updatedAt := time.Now().UTC()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO execution_settings(id, mode, updated_at)
		 VALUES(1, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET mode=excluded.mode, updated_at=excluded.updated_at`,
		mode,
		updatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return settings, err
	}
	return ExecutionSettings{Mode: mode, UpdatedAt: updatedAt}, nil
}

func (s *Store) CreateMistakeReview(ctx context.Context, review MistakeReview) (*MistakeReview, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO mistake_reviews(prediction_id, round_id, category, notes, created_at) VALUES(?,?,?,?,?)`,
		review.PredictionID,
		review.RoundID,
		review.Category,
		review.Notes,
		review.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	review.ID = id
	return &review, nil
}

func (s *Store) CreateStrategyExperiment(ctx context.Context, e StrategyExperiment) (*StrategyExperiment, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO strategy_experiments(
			round_id,
			created_at,
			strategy_name,
			prediction,
			confidence,
			score,
			features_json,
			reason,
			actual_result,
			pnl,
			was_correct,
			paper_market_slug,
			paper_fill_status,
			paper_entry_price,
			paper_effective_entry_price,
			paper_shares,
			paper_cost,
			paper_payout,
			paper_pnl,
			paper_reason
		) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		e.RoundID,
		e.CreatedAt.UTC().Format(time.RFC3339Nano),
		e.StrategyName,
		string(e.Prediction),
		e.Confidence,
		e.Score,
		e.FeaturesJSON,
		e.Reason,
		nil,
		e.PnL,
		nil,
		nullString(e.PaperMarketSlug),
		nullString(e.PaperFillStatus),
		nullableFloat(e.PaperEntryPrice),
		nullableFloat(e.PaperEffectiveEntryPrice),
		nullableFloat(e.PaperShares),
		nullableFloat(e.PaperCost),
		nullableFloat(e.PaperPayout),
		nullableFloat(e.PaperPnL),
		nullString(e.PaperReason),
	)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	e.ID = id
	return &e, nil
}

func (s *Store) ListStrategyExperiments(ctx context.Context, limit, offset int, signalsOnly bool) ([]StrategyExperiment, error) {
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	roundFilter := ""
	if signalsOnly {
		roundFilter = `WHERE EXISTS (
			SELECT 1
			FROM strategy_experiments signal_filter
			WHERE signal_filter.round_id = strategy_experiments.round_id
			  AND signal_filter.prediction <> 'SKIP'
		)`
	}
	rows, err := s.db.QueryContext(ctx,
		strategyExperimentSelectSQL()+`
		 FROM strategy_experiments
		 WHERE round_id IN (
		 	SELECT round_id
		 	FROM (
		 		SELECT DISTINCT round_id
		 		FROM strategy_experiments
		 		`+roundFilter+`
		 		ORDER BY round_id DESC
		 		LIMIT ? OFFSET ?
		 	)
		 )
		 ORDER BY round_id DESC, id ASC`,
		limit,
		offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]StrategyExperiment, 0)
	for rows.Next() {
		item, err := scanStrategyExperiment(rows)
		if err != nil {
			return nil, err
		}
		if item != nil {
			result = append(result, *item)
		}
	}
	return result, rows.Err()
}

func (s *Store) ListResolvedStrategyExperiments(ctx context.Context, limit int) ([]StrategyExperiment, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx,
		strategyExperimentSelectSQL()+`
		 FROM strategy_experiments
		 WHERE actual_result IS NOT NULL AND was_correct IS NOT NULL
		 ORDER BY id DESC
		 LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]StrategyExperiment, 0, limit)
	for rows.Next() {
		item, err := scanStrategyExperiment(rows)
		if err != nil {
			return nil, err
		}
		if item != nil {
			result = append(result, *item)
		}
	}
	// Reverse to oldest->newest for stable window/streak logic.
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result, rows.Err()
}

func (s *Store) CreateAutoLearnEvent(ctx context.Context, e AutoLearnEvent) (*AutoLearnEvent, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO autolearn_events(
			created_at,
			reason,
			baseline_trades,
			baseline_win_rate,
			eval_window,
			old_min_confidence,
			new_min_confidence,
			old_active_up_threshold,
			new_active_up_threshold,
			old_active_down_threshold,
			new_active_down_threshold,
			old_weight_baseline,
			new_weight_baseline,
			old_weight_asymmetric,
			new_weight_asymmetric,
			old_weight_hard_vol_guard,
			new_weight_hard_vol_guard,
			old_weight_state_transition,
			new_weight_state_transition
		) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		e.CreatedAt.UTC().Format(time.RFC3339Nano),
		e.Reason,
		e.BaselineTrades,
		e.BaselineWinRate,
		e.EvalWindow,
		e.OldMinConfidence,
		e.NewMinConfidence,
		e.OldActiveUPThreshold,
		e.NewActiveUPThreshold,
		e.OldActiveDownThreshold,
		e.NewActiveDownThreshold,
		e.OldWeightBaseline,
		e.NewWeightBaseline,
		e.OldWeightAsymmetric,
		e.NewWeightAsymmetric,
		e.OldWeightHardVolGuard,
		e.NewWeightHardVolGuard,
		e.OldWeightStateTransition,
		e.NewWeightStateTransition,
	)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	e.ID = id
	return &e, nil
}

func (s *Store) ListAutoLearnEvents(ctx context.Context, limit int) ([]AutoLearnEvent, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT
			id,
			created_at,
			reason,
			baseline_trades,
			baseline_win_rate,
			eval_window,
			old_min_confidence,
			new_min_confidence,
			old_active_up_threshold,
			new_active_up_threshold,
			old_active_down_threshold,
			new_active_down_threshold,
			old_weight_baseline,
			new_weight_baseline,
			old_weight_asymmetric,
			new_weight_asymmetric,
			old_weight_hard_vol_guard,
			new_weight_hard_vol_guard,
			old_weight_state_transition,
			new_weight_state_transition
		FROM autolearn_events
		ORDER BY id DESC
		LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]AutoLearnEvent, 0, limit)
	for rows.Next() {
		var (
			item      AutoLearnEvent
			createdAt string
		)
		if err := rows.Scan(
			&item.ID,
			&createdAt,
			&item.Reason,
			&item.BaselineTrades,
			&item.BaselineWinRate,
			&item.EvalWindow,
			&item.OldMinConfidence,
			&item.NewMinConfidence,
			&item.OldActiveUPThreshold,
			&item.NewActiveUPThreshold,
			&item.OldActiveDownThreshold,
			&item.NewActiveDownThreshold,
			&item.OldWeightBaseline,
			&item.NewWeightBaseline,
			&item.OldWeightAsymmetric,
			&item.NewWeightAsymmetric,
			&item.OldWeightHardVolGuard,
			&item.NewWeightHardVolGuard,
			&item.OldWeightStateTransition,
			&item.NewWeightStateTransition,
		); err != nil {
			return nil, err
		}
		parsed, err := time.Parse(time.RFC3339Nano, createdAt)
		if err != nil {
			return nil, err
		}
		item.CreatedAt = parsed
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Store) ListResolvedPredictionsAfter(ctx context.Context, createdAfter time.Time, limit int) ([]Prediction, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx,
		predictionSelectSQL()+`
		 FROM predictions
		 WHERE was_correct IS NOT NULL AND created_at > ?
		 ORDER BY created_at ASC
		 LIMIT ?`,
		createdAfter.UTC().Format(time.RFC3339Nano),
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]Prediction, 0, limit)
	for rows.Next() {
		p, err := scanPrediction(rows)
		if err != nil {
			return nil, err
		}
		if p != nil {
			result = append(result, *p)
		}
	}
	return result, rows.Err()
}

func (s *Store) ListStrategyExperimentsByRound(ctx context.Context, roundID int64) ([]StrategyExperiment, error) {
	rows, err := s.db.QueryContext(ctx,
		strategyExperimentSelectSQL()+`
		 FROM strategy_experiments WHERE round_id=? ORDER BY id ASC`,
		roundID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]StrategyExperiment, 0)
	for rows.Next() {
		item, err := scanStrategyExperiment(rows)
		if err != nil {
			return nil, err
		}
		if item != nil {
			result = append(result, *item)
		}
	}
	return result, rows.Err()
}

func (s *Store) ResolveStrategyExperiment(ctx context.Context, experimentID int64, actualResult rounds.Result, pnl float64, wasCorrect *bool) error {
	var wasCorrectValue any
	if wasCorrect != nil {
		if *wasCorrect {
			wasCorrectValue = 1
		} else {
			wasCorrectValue = 0
		}
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE strategy_experiments SET actual_result=?, pnl=?, was_correct=? WHERE id=?`,
		string(actualResult),
		pnl,
		wasCorrectValue,
		experimentID,
	)
	return err
}

func (s *Store) ResolveStrategyExperimentPaper(ctx context.Context, experimentID int64, payout *float64, pnl *float64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE strategy_experiments SET paper_payout=?, paper_pnl=? WHERE id=?`,
		nullableFloat(payout),
		nullableFloat(pnl),
		experimentID,
	)
	return err
}

func (s *Store) UpdateStrategyExperimentPaperEntry(ctx context.Context, experimentID int64, e StrategyExperiment) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE strategy_experiments
		 SET paper_market_slug=?,
		     paper_fill_status=?,
		     paper_entry_price=?,
		     paper_effective_entry_price=?,
		     paper_shares=?,
		     paper_cost=?,
		     paper_reason=?
		 WHERE id=?`,
		nullString(e.PaperMarketSlug),
		nullString(e.PaperFillStatus),
		nullableFloat(e.PaperEntryPrice),
		nullableFloat(e.PaperEffectiveEntryPrice),
		nullableFloat(e.PaperShares),
		nullableFloat(e.PaperCost),
		nullString(e.PaperReason),
		experimentID,
	)
	return err
}

func (s *Store) ListMistakeReviews(ctx context.Context, limit int) ([]MistakeReview, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, prediction_id, round_id, category, notes, created_at FROM mistake_reviews ORDER BY id DESC LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]MistakeReview, 0)
	for rows.Next() {
		var (
			r  MistakeReview
			ts string
		)
		if err := rows.Scan(&r.ID, &r.PredictionID, &r.RoundID, &r.Category, &r.Notes, &ts); err != nil {
			return nil, err
		}
		parsed, err := time.Parse(time.RFC3339Nano, ts)
		if err != nil {
			return nil, err
		}
		r.CreatedAt = parsed
		result = append(result, r)
	}
	return result, rows.Err()
}

func (s *Store) ListAllMistakeReviews(ctx context.Context) ([]MistakeReview, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, prediction_id, round_id, category, notes, created_at FROM mistake_reviews ORDER BY id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]MistakeReview, 0)
	for rows.Next() {
		var (
			r  MistakeReview
			ts string
		)
		if err := rows.Scan(&r.ID, &r.PredictionID, &r.RoundID, &r.Category, &r.Notes, &ts); err != nil {
			return nil, err
		}
		parsed, err := time.Parse(time.RFC3339Nano, ts)
		if err != nil {
			return nil, err
		}
		r.CreatedAt = parsed
		result = append(result, r)
	}
	return result, rows.Err()
}

func (s *Store) GetStrategyConfig(ctx context.Context) (strategy.Config, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT
			min_confidence,
			virtual_amount,
			paper_entry_amount,
			paper_wait_for_target_coefficient,
			paper_target_coefficient,
			paper_trail_after_target,
			paper_trailing_reversal_pct,
			active_up_threshold,
			active_down_threshold,
			shadow_weight_baseline,
			shadow_weight_asymmetric,
			shadow_weight_hard_vol_guard,
			shadow_weight_state_transition,
			shadow_entry_baseline,
			shadow_entry_asymmetric,
			shadow_entry_hard_vol_guard,
			shadow_entry_state_transition,
			shadow_entry_session_router,
			shadow_entry_precision_ensemble,
			shadow_trade_baseline,
			shadow_trade_asymmetric,
			shadow_trade_hard_vol_guard,
			shadow_trade_state_transition,
			shadow_trade_session_router,
			shadow_trade_precision_ensemble
		 FROM strategy_configs
		 WHERE is_active=1
		 ORDER BY id DESC
		 LIMIT 1`,
	)
	var (
		cfg                           strategy.Config
		paperWaitForTargetCoefficient int
		paperTrailAfterTarget         int
		shadowEntryBaseline           int
		shadowEntryAsymmetric         int
		shadowEntryHardVolGuard       int
		shadowEntryStateTransition    int
		shadowEntrySessionRouter      int
		shadowEntryPrecisionEnsemble  int
		shadowTradeBaseline           int
		shadowTradeAsymmetric         int
		shadowTradeHardVolGuard       int
		shadowTradeStateTransition    int
		shadowTradeSessionRouter      int
		shadowTradePrecisionEnsemble  int
	)
	if err := row.Scan(
		&cfg.MinConfidence,
		&cfg.VirtualAmount,
		&cfg.PaperEntryAmount,
		&paperWaitForTargetCoefficient,
		&cfg.PaperTargetCoefficient,
		&paperTrailAfterTarget,
		&cfg.PaperTrailingReversalPct,
		&cfg.ActiveUPThreshold,
		&cfg.ActiveDownThreshold,
		&cfg.ShadowWeightBaseline,
		&cfg.ShadowWeightAsymmetric,
		&cfg.ShadowWeightHardVolGuard,
		&cfg.ShadowWeightStateTransition,
		&shadowEntryBaseline,
		&shadowEntryAsymmetric,
		&shadowEntryHardVolGuard,
		&shadowEntryStateTransition,
		&shadowEntrySessionRouter,
		&shadowEntryPrecisionEnsemble,
		&shadowTradeBaseline,
		&shadowTradeAsymmetric,
		&shadowTradeHardVolGuard,
		&shadowTradeStateTransition,
		&shadowTradeSessionRouter,
		&shadowTradePrecisionEnsemble,
	); err != nil {
		return cfg, err
	}
	cfg.ShadowEntryBaseline = intToBool(shadowEntryBaseline)
	cfg.PaperWaitForTargetCoefficient = intToBool(paperWaitForTargetCoefficient)
	cfg.PaperTrailAfterTarget = intToBool(paperTrailAfterTarget)
	cfg.ShadowEntryAsymmetric = intToBool(shadowEntryAsymmetric)
	cfg.ShadowEntryHardVolGuard = intToBool(shadowEntryHardVolGuard)
	cfg.ShadowEntryStateTransition = intToBool(shadowEntryStateTransition)
	cfg.ShadowEntrySessionRouter = intToBool(shadowEntrySessionRouter)
	cfg.ShadowEntryPrecisionEnsemble = intToBool(shadowEntryPrecisionEnsemble)
	cfg.ShadowTradeBaseline = intToBool(shadowTradeBaseline)
	cfg.ShadowTradeAsymmetric = intToBool(shadowTradeAsymmetric)
	cfg.ShadowTradeHardVolGuard = intToBool(shadowTradeHardVolGuard)
	cfg.ShadowTradeStateTransition = intToBool(shadowTradeStateTransition)
	cfg.ShadowTradeSessionRouter = intToBool(shadowTradeSessionRouter)
	cfg.ShadowTradePrecisionEnsemble = intToBool(shadowTradePrecisionEnsemble)
	return strategy.NormalizeConfig(cfg), nil
}

func (s *Store) UpdateStrategyConfig(ctx context.Context, cfg strategy.Config) error {
	cfg = strategy.NormalizeConfig(cfg)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `UPDATE strategy_configs SET is_active=0 WHERE is_active=1`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO strategy_configs(
			min_confidence,
			virtual_amount,
			paper_entry_amount,
			paper_wait_for_target_coefficient,
			paper_target_coefficient,
			paper_trail_after_target,
			paper_trailing_reversal_pct,
			active_up_threshold,
			active_down_threshold,
			shadow_weight_baseline,
			shadow_weight_asymmetric,
			shadow_weight_hard_vol_guard,
			shadow_weight_state_transition,
			shadow_entry_baseline,
			shadow_entry_asymmetric,
			shadow_entry_hard_vol_guard,
			shadow_entry_state_transition,
			shadow_entry_session_router,
			shadow_entry_precision_ensemble,
			shadow_trade_baseline,
			shadow_trade_asymmetric,
			shadow_trade_hard_vol_guard,
			shadow_trade_state_transition,
			shadow_trade_session_router,
			shadow_trade_precision_ensemble,
			updated_at,
			is_active
		) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)`,
		cfg.MinConfidence,
		cfg.VirtualAmount,
		cfg.PaperEntryAmount,
		boolToInt(cfg.PaperWaitForTargetCoefficient),
		cfg.PaperTargetCoefficient,
		boolToInt(cfg.PaperTrailAfterTarget),
		cfg.PaperTrailingReversalPct,
		cfg.ActiveUPThreshold,
		cfg.ActiveDownThreshold,
		cfg.ShadowWeightBaseline,
		cfg.ShadowWeightAsymmetric,
		cfg.ShadowWeightHardVolGuard,
		cfg.ShadowWeightStateTransition,
		boolToInt(cfg.ShadowEntryBaseline),
		boolToInt(cfg.ShadowEntryAsymmetric),
		boolToInt(cfg.ShadowEntryHardVolGuard),
		boolToInt(cfg.ShadowEntryStateTransition),
		boolToInt(cfg.ShadowEntrySessionRouter),
		boolToInt(cfg.ShadowEntryPrecisionEnsemble),
		boolToInt(cfg.ShadowTradeBaseline),
		boolToInt(cfg.ShadowTradeAsymmetric),
		boolToInt(cfg.ShadowTradeHardVolGuard),
		boolToInt(cfg.ShadowTradeStateTransition),
		boolToInt(cfg.ShadowTradeSessionRouter),
		boolToInt(cfg.ShadowTradePrecisionEnsemble),
		nowString(),
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) ResetSimulationData(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, query := range []string{
		`DELETE FROM trade_executions`,
		`DELETE FROM mistake_reviews`,
		`DELETE FROM strategy_experiments`,
		`DELETE FROM autolearn_events`,
		`DELETE FROM predictions`,
		`DELETE FROM rounds`,
		`DELETE FROM price_ticks`,
		`DELETE FROM sqlite_sequence WHERE name IN ('trade_executions','autolearn_events','mistake_reviews','strategy_experiments','predictions','rounds','price_ticks')`,
	} {
		if _, err := tx.ExecContext(ctx, query); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func nowString() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func (s *Store) ensureStrategyConfigColumns() error {
	required := map[string]string{
		"active_up_threshold":               "ALTER TABLE strategy_configs ADD COLUMN active_up_threshold INTEGER NOT NULL DEFAULT 2",
		"active_down_threshold":             "ALTER TABLE strategy_configs ADD COLUMN active_down_threshold INTEGER NOT NULL DEFAULT -1",
		"paper_entry_amount":                "ALTER TABLE strategy_configs ADD COLUMN paper_entry_amount REAL NOT NULL DEFAULT 1",
		"paper_wait_for_target_coefficient": "ALTER TABLE strategy_configs ADD COLUMN paper_wait_for_target_coefficient INTEGER NOT NULL DEFAULT 0",
		"paper_target_coefficient":          "ALTER TABLE strategy_configs ADD COLUMN paper_target_coefficient REAL NOT NULL DEFAULT 2.1",
		"paper_trail_after_target":          "ALTER TABLE strategy_configs ADD COLUMN paper_trail_after_target INTEGER NOT NULL DEFAULT 0",
		"paper_trailing_reversal_pct":       "ALTER TABLE strategy_configs ADD COLUMN paper_trailing_reversal_pct REAL NOT NULL DEFAULT 3",
		"shadow_weight_baseline":            "ALTER TABLE strategy_configs ADD COLUMN shadow_weight_baseline REAL NOT NULL DEFAULT 1",
		"shadow_weight_asymmetric":          "ALTER TABLE strategy_configs ADD COLUMN shadow_weight_asymmetric REAL NOT NULL DEFAULT 1",
		"shadow_weight_hard_vol_guard":      "ALTER TABLE strategy_configs ADD COLUMN shadow_weight_hard_vol_guard REAL NOT NULL DEFAULT 1",
		"shadow_weight_state_transition":    "ALTER TABLE strategy_configs ADD COLUMN shadow_weight_state_transition REAL NOT NULL DEFAULT 1",
		"shadow_entry_baseline":             "ALTER TABLE strategy_configs ADD COLUMN shadow_entry_baseline INTEGER NOT NULL DEFAULT 0",
		"shadow_entry_asymmetric":           "ALTER TABLE strategy_configs ADD COLUMN shadow_entry_asymmetric INTEGER NOT NULL DEFAULT 0",
		"shadow_entry_hard_vol_guard":       "ALTER TABLE strategy_configs ADD COLUMN shadow_entry_hard_vol_guard INTEGER NOT NULL DEFAULT 0",
		"shadow_entry_state_transition":     "ALTER TABLE strategy_configs ADD COLUMN shadow_entry_state_transition INTEGER NOT NULL DEFAULT 0",
		"shadow_entry_session_router":       "ALTER TABLE strategy_configs ADD COLUMN shadow_entry_session_router INTEGER NOT NULL DEFAULT 0",
		"shadow_entry_precision_ensemble":   "ALTER TABLE strategy_configs ADD COLUMN shadow_entry_precision_ensemble INTEGER NOT NULL DEFAULT 0",
		"shadow_trade_baseline":             "ALTER TABLE strategy_configs ADD COLUMN shadow_trade_baseline INTEGER NOT NULL DEFAULT 0",
		"shadow_trade_asymmetric":           "ALTER TABLE strategy_configs ADD COLUMN shadow_trade_asymmetric INTEGER NOT NULL DEFAULT 0",
		"shadow_trade_hard_vol_guard":       "ALTER TABLE strategy_configs ADD COLUMN shadow_trade_hard_vol_guard INTEGER NOT NULL DEFAULT 0",
		"shadow_trade_state_transition":     "ALTER TABLE strategy_configs ADD COLUMN shadow_trade_state_transition INTEGER NOT NULL DEFAULT 0",
		"shadow_trade_session_router":       "ALTER TABLE strategy_configs ADD COLUMN shadow_trade_session_router INTEGER NOT NULL DEFAULT 0",
		"shadow_trade_precision_ensemble":   "ALTER TABLE strategy_configs ADD COLUMN shadow_trade_precision_ensemble INTEGER NOT NULL DEFAULT 0",
	}

	existing := map[string]bool{}
	rows, err := s.db.Query(`PRAGMA table_info(strategy_configs)`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultValue, &pk); err != nil {
			return err
		}
		existing[name] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for name, ddl := range required {
		if existing[name] {
			continue
		}
		if _, err := s.db.Exec(ddl); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ensurePredictionPaperColumns() error {
	required := map[string]string{
		"paper_market_slug":           "ALTER TABLE predictions ADD COLUMN paper_market_slug TEXT",
		"paper_fill_status":           "ALTER TABLE predictions ADD COLUMN paper_fill_status TEXT",
		"paper_entry_price":           "ALTER TABLE predictions ADD COLUMN paper_entry_price REAL",
		"paper_effective_entry_price": "ALTER TABLE predictions ADD COLUMN paper_effective_entry_price REAL",
		"paper_shares":                "ALTER TABLE predictions ADD COLUMN paper_shares REAL",
		"paper_cost":                  "ALTER TABLE predictions ADD COLUMN paper_cost REAL",
		"paper_payout":                "ALTER TABLE predictions ADD COLUMN paper_payout REAL",
		"paper_pnl":                   "ALTER TABLE predictions ADD COLUMN paper_pnl REAL",
		"paper_reason":                "ALTER TABLE predictions ADD COLUMN paper_reason TEXT",
	}

	existing := map[string]bool{}
	rows, err := s.db.Query(`PRAGMA table_info(predictions)`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultValue, &pk); err != nil {
			return err
		}
		existing[name] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for name, ddl := range required {
		if existing[name] {
			continue
		}
		if _, err := s.db.Exec(ddl); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ensureStrategyExperimentPaperColumns() error {
	required := map[string]string{
		"paper_market_slug":           "ALTER TABLE strategy_experiments ADD COLUMN paper_market_slug TEXT",
		"paper_fill_status":           "ALTER TABLE strategy_experiments ADD COLUMN paper_fill_status TEXT",
		"paper_entry_price":           "ALTER TABLE strategy_experiments ADD COLUMN paper_entry_price REAL",
		"paper_effective_entry_price": "ALTER TABLE strategy_experiments ADD COLUMN paper_effective_entry_price REAL",
		"paper_shares":                "ALTER TABLE strategy_experiments ADD COLUMN paper_shares REAL",
		"paper_cost":                  "ALTER TABLE strategy_experiments ADD COLUMN paper_cost REAL",
		"paper_payout":                "ALTER TABLE strategy_experiments ADD COLUMN paper_payout REAL",
		"paper_pnl":                   "ALTER TABLE strategy_experiments ADD COLUMN paper_pnl REAL",
		"paper_reason":                "ALTER TABLE strategy_experiments ADD COLUMN paper_reason TEXT",
	}

	existing := map[string]bool{}
	rows, err := s.db.Query(`PRAGMA table_info(strategy_experiments)`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultValue, &pk); err != nil {
			return err
		}
		existing[name] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for name, ddl := range required {
		if existing[name] {
			continue
		}
		if _, err := s.db.Exec(ddl); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ensureTradeExecutionColumns() error {
	required := map[string]string{
		"experiment_id": "ALTER TABLE trade_executions ADD COLUMN experiment_id INTEGER",
		"source":        "ALTER TABLE trade_executions ADD COLUMN source TEXT NOT NULL DEFAULT 'active'",
		"strategy_name": "ALTER TABLE trade_executions ADD COLUMN strategy_name TEXT NOT NULL DEFAULT 'active'",
	}

	existing := map[string]bool{}
	rows, err := s.db.Query(`PRAGMA table_info(trade_executions)`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultValue, &pk); err != nil {
			return err
		}
		existing[name] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for name, ddl := range required {
		if existing[name] {
			continue
		}
		if _, err := s.db.Exec(ddl); err != nil {
			return err
		}
	}
	if _, err := s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_trade_executions_experiment_id ON trade_executions(experiment_id)`); err != nil {
		return err
	}
	return nil
}

func (s *Store) ensureExecutionSettings() error {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM execution_settings WHERE id=1`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	_, err := s.db.Exec(
		`INSERT INTO execution_settings(id, mode, updated_at) VALUES(1, ?, ?)`,
		"disabled",
		nowString(),
	)
	return err
}

func (s *Store) quickCheck() error {
	row := s.db.QueryRow(`PRAGMA quick_check;`)
	var result string
	if err := row.Scan(&result); err != nil {
		return fmt.Errorf("sqlite quick_check failed: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("sqlite quick_check failed: %s", result)
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func predictionSelectSQL() string {
	return `SELECT
		id,
		round_id,
		created_at,
		prediction,
		confidence,
		score,
		virtual_amount,
		pnl,
		was_correct,
		features_json,
		reason,
		paper_market_slug,
		paper_fill_status,
		paper_entry_price,
		paper_effective_entry_price,
		paper_shares,
		paper_cost,
		paper_payout,
		paper_pnl,
		paper_reason`
}

func strategyExperimentSelectSQL() string {
	return `SELECT
		id,
		round_id,
		created_at,
		strategy_name,
		prediction,
		confidence,
		score,
		features_json,
		reason,
		actual_result,
		pnl,
		was_correct,
		paper_market_slug,
		paper_fill_status,
		paper_entry_price,
		paper_effective_entry_price,
		paper_shares,
		paper_cost,
		paper_payout,
		paper_pnl,
		paper_reason`
}

func tradeExecutionSelectSQL() string {
	return `SELECT
		id,
		prediction_id,
		experiment_id,
		round_id,
		created_at,
		source,
		strategy_name,
		mode,
		status,
		market_slug,
		token_id,
		prediction,
		side,
		order_type,
		amount,
		max_price,
		confidence,
		reason,
		request_json,
		response_json,
		error`
}

func nullableFloat(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableInt64(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func defaultString(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func normalizeExecutionMode(mode string) string {
	switch mode {
	case "disabled", "dry_run", "webhook":
		return mode
	default:
		return ""
	}
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func intToBool(value int) bool {
	return value != 0
}

func scanRound(s scanner) (*rounds.Round, error) {
	var (
		r         rounds.Round
		startTime string
		endTime   string
		result    sql.NullString
		status    string
	)
	if err := s.Scan(&r.ID, &startTime, &endTime, &r.OpenPrice, &r.ClosePrice, &result, &status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	start, err := time.Parse(time.RFC3339Nano, startTime)
	if err != nil {
		return nil, fmt.Errorf("parse round start_time: %w", err)
	}
	end, err := time.Parse(time.RFC3339Nano, endTime)
	if err != nil {
		return nil, fmt.Errorf("parse round end_time: %w", err)
	}
	r.StartTime = start
	r.EndTime = end
	r.Status = rounds.Status(status)
	if result.Valid {
		r.Result = rounds.Result(result.String)
	}
	return &r, nil
}

func scanPrediction(s scanner) (*Prediction, error) {
	var (
		p                        Prediction
		createdAt                string
		prediction               string
		wasCorrectRaw            sql.NullInt64
		paperMarketSlug          sql.NullString
		paperFillStatus          sql.NullString
		paperEntryPrice          sql.NullFloat64
		paperEffectiveEntryPrice sql.NullFloat64
		paperShares              sql.NullFloat64
		paperCost                sql.NullFloat64
		paperPayout              sql.NullFloat64
		paperPnL                 sql.NullFloat64
		paperReason              sql.NullString
	)

	if err := s.Scan(
		&p.ID,
		&p.RoundID,
		&createdAt,
		&prediction,
		&p.Confidence,
		&p.Score,
		&p.VirtualAmount,
		&p.PnL,
		&wasCorrectRaw,
		&p.FeaturesJSON,
		&p.Reason,
		&paperMarketSlug,
		&paperFillStatus,
		&paperEntryPrice,
		&paperEffectiveEntryPrice,
		&paperShares,
		&paperCost,
		&paperPayout,
		&paperPnL,
		&paperReason,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	parsed, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, err
	}
	p.CreatedAt = parsed
	p.Prediction = strategy.Direction(prediction)
	if wasCorrectRaw.Valid {
		value := wasCorrectRaw.Int64 == 1
		p.WasCorrect = &value
	}
	if paperMarketSlug.Valid {
		p.PaperMarketSlug = paperMarketSlug.String
	}
	if paperFillStatus.Valid {
		p.PaperFillStatus = paperFillStatus.String
	}
	if paperEntryPrice.Valid {
		p.PaperEntryPrice = &paperEntryPrice.Float64
	}
	if paperEffectiveEntryPrice.Valid {
		p.PaperEffectiveEntryPrice = &paperEffectiveEntryPrice.Float64
	}
	if paperShares.Valid {
		p.PaperShares = &paperShares.Float64
	}
	if paperCost.Valid {
		p.PaperCost = &paperCost.Float64
	}
	if paperPayout.Valid {
		p.PaperPayout = &paperPayout.Float64
	}
	if paperPnL.Valid {
		p.PaperPnL = &paperPnL.Float64
	}
	if paperReason.Valid {
		p.PaperReason = paperReason.String
	}
	return &p, nil
}

func scanTradeExecution(s scanner) (*TradeExecution, error) {
	var (
		e            TradeExecution
		createdAt    string
		experimentID sql.NullInt64
		marketSlug   sql.NullString
		tokenID      sql.NullString
		prediction   string
		maxPrice     sql.NullFloat64
		requestJSON  sql.NullString
		responseJSON sql.NullString
		errorText    sql.NullString
	)

	if err := s.Scan(
		&e.ID,
		&e.PredictionID,
		&experimentID,
		&e.RoundID,
		&createdAt,
		&e.Source,
		&e.StrategyName,
		&e.Mode,
		&e.Status,
		&marketSlug,
		&tokenID,
		&prediction,
		&e.Side,
		&e.OrderType,
		&e.Amount,
		&maxPrice,
		&e.Confidence,
		&e.Reason,
		&requestJSON,
		&responseJSON,
		&errorText,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	parsed, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, err
	}
	e.CreatedAt = parsed
	e.Prediction = strategy.Direction(prediction)
	if experimentID.Valid {
		value := experimentID.Int64
		e.ExperimentID = &value
	}
	if marketSlug.Valid {
		e.MarketSlug = marketSlug.String
	}
	if tokenID.Valid {
		e.TokenID = tokenID.String
	}
	if maxPrice.Valid {
		e.MaxPrice = &maxPrice.Float64
	}
	if requestJSON.Valid {
		e.RequestJSON = requestJSON.String
	}
	if responseJSON.Valid {
		e.ResponseJSON = responseJSON.String
	}
	if errorText.Valid {
		e.Error = errorText.String
	}
	return &e, nil
}

func scanStrategyExperiment(s scanner) (*StrategyExperiment, error) {
	var (
		e                        StrategyExperiment
		createdAt                string
		prediction               string
		actualResult             sql.NullString
		wasCorrectRaw            sql.NullInt64
		paperMarketSlug          sql.NullString
		paperFillStatus          sql.NullString
		paperEntryPrice          sql.NullFloat64
		paperEffectiveEntryPrice sql.NullFloat64
		paperShares              sql.NullFloat64
		paperCost                sql.NullFloat64
		paperPayout              sql.NullFloat64
		paperPnL                 sql.NullFloat64
		paperReason              sql.NullString
	)
	if err := s.Scan(
		&e.ID,
		&e.RoundID,
		&createdAt,
		&e.StrategyName,
		&prediction,
		&e.Confidence,
		&e.Score,
		&e.FeaturesJSON,
		&e.Reason,
		&actualResult,
		&e.PnL,
		&wasCorrectRaw,
		&paperMarketSlug,
		&paperFillStatus,
		&paperEntryPrice,
		&paperEffectiveEntryPrice,
		&paperShares,
		&paperCost,
		&paperPayout,
		&paperPnL,
		&paperReason,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	parsed, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, err
	}
	e.CreatedAt = parsed
	e.Prediction = strategy.Direction(prediction)
	if actualResult.Valid {
		e.ActualResult = rounds.Result(actualResult.String)
	}
	if wasCorrectRaw.Valid {
		value := wasCorrectRaw.Int64 == 1
		e.WasCorrect = &value
	}
	if paperMarketSlug.Valid {
		e.PaperMarketSlug = paperMarketSlug.String
	}
	if paperFillStatus.Valid {
		e.PaperFillStatus = paperFillStatus.String
	}
	if paperEntryPrice.Valid {
		e.PaperEntryPrice = &paperEntryPrice.Float64
	}
	if paperEffectiveEntryPrice.Valid {
		e.PaperEffectiveEntryPrice = &paperEffectiveEntryPrice.Float64
	}
	if paperShares.Valid {
		e.PaperShares = &paperShares.Float64
	}
	if paperCost.Valid {
		e.PaperCost = &paperCost.Float64
	}
	if paperPayout.Valid {
		e.PaperPayout = &paperPayout.Float64
	}
	if paperPnL.Valid {
		e.PaperPnL = &paperPnL.Float64
	}
	if paperReason.Valid {
		e.PaperReason = paperReason.String
	}
	return &e, nil
}
