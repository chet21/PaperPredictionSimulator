export type Direction = "UP" | "DOWN" | "SKIP";
export type RoundResult = "UP" | "DOWN" | "DRAW";

export interface PriceTick {
  timestamp: string;
  price: number;
  source: string;
}

export interface PolymarketReference {
  round_slug: string;
  round_start: string;
  round_end: string;
  resolution_source: string;
  price_to_beat?: number;
  final_price?: number;
  reference_price?: number;
  reference_price_type:
    | "none"
    | "price_to_beat"
    | "final_price"
    | "historical_final_price"
    | "historical_price_to_beat";
  up_price?: number;
  down_price?: number;
  market_last_trade_price?: number;
  market_resolution_basis: string;
  source: string;
}

export interface MarketCurrent {
  tick?: PriceTick;
  reference?: PolymarketReference;
  delta?: number;
  delta_pct?: number;
}

export interface Round {
  id: number;
  start_time: string;
  end_time: string;
  open_price: number;
  close_price: number;
  result: RoundResult;
  status: "OPEN" | "CLOSED";
}

export interface Prediction {
  id: number;
  round_id: number;
  created_at: string;
  prediction: Direction;
  confidence: number;
  score: number;
  virtual_amount: number;
  pnl: number;
  was_correct: boolean | null;
  features_json: string;
  reason: string;
  paper_market_slug?: string;
  paper_fill_status?: string;
  paper_entry_price?: number | null;
  paper_effective_entry_price?: number | null;
  paper_shares?: number | null;
  paper_cost?: number | null;
  paper_payout?: number | null;
  paper_pnl?: number | null;
  paper_reason?: string;
}

export interface TradeExecution {
  id: number;
  prediction_id: number;
  experiment_id?: number | null;
  round_id: number;
  created_at: string;
  source: string;
  strategy_name: string;
  mode: string;
  status: string;
  market_slug?: string;
  token_id?: string;
  prediction: Direction;
  side: string;
  order_type: string;
  amount: number;
  max_price?: number | null;
  confidence: number;
  reason: string;
  request_json?: string;
  response_json?: string;
  error?: string;
}

export type ExecutionMode = "disabled" | "dry_run" | "webhook";

export interface ExecutionSettings {
  mode: ExecutionMode;
  updated_at: string;
  production_webhook_available: boolean;
  production_webhook_reason: string;
}

export interface MistakeReview {
  id: number;
  prediction_id: number;
  round_id: number;
  category: string;
  notes: string;
  created_at: string;
}

export interface StrategyConfig {
  min_confidence: number;
  virtual_amount: number;
  paper_entry_amount: number;
  paper_wait_for_target_coefficient: boolean;
  paper_target_coefficient: number;
  paper_trail_after_target: boolean;
  paper_trailing_reversal_pct: number;
  active_up_threshold: number;
  active_down_threshold: number;
  shadow_weight_baseline: number;
  shadow_weight_asymmetric: number;
  shadow_weight_hard_vol_guard: number;
  shadow_weight_state_transition: number;
  shadow_entry_baseline: boolean;
  shadow_entry_asymmetric: boolean;
  shadow_entry_hard_vol_guard: boolean;
  shadow_entry_state_transition: boolean;
  shadow_entry_session_router: boolean;
  shadow_entry_precision_ensemble: boolean;
  shadow_trade_baseline: boolean;
  shadow_trade_asymmetric: boolean;
  shadow_trade_hard_vol_guard: boolean;
  shadow_trade_state_transition: boolean;
  shadow_trade_session_router: boolean;
  shadow_trade_precision_ensemble: boolean;
}

export interface AutoLearnEvent {
  id: number;
  created_at: string;
  reason: string;
  baseline_trades: number;
  baseline_win_rate: number;
  eval_window: number;
  old_min_confidence: number;
  new_min_confidence: number;
  old_active_up_threshold: number;
  new_active_up_threshold: number;
  old_active_down_threshold: number;
  new_active_down_threshold: number;
  old_weight_baseline: number;
  new_weight_baseline: number;
  old_weight_asymmetric: number;
  new_weight_asymmetric: number;
  old_weight_hard_vol_guard: number;
  new_weight_hard_vol_guard: number;
  old_weight_state_transition: number;
  new_weight_state_transition: number;
  post_trades: number;
  post_win_rate: number;
  outcome: "pending" | "better" | "worse" | "neutral";
  outcome_win_rate_delta: number;
}

export interface ConfidenceBucket {
  label: string;
  total: number;
  wins: number;
  accuracy: number;
}

export interface AnalyticsSummary {
  total_predictions: number;
  win_rate: number;
  virtual_balance: number;
  max_drawdown: number;
  longest_win_streak: number;
  longest_loss_streak: number;
  up_accuracy: number;
  down_accuracy: number;
  accuracy_by_confidence_bucket: ConfidenceBucket[];
}

export interface DiagnosticsBucket {
  total: number;
  wins: number;
  losses: number;
  win_rate: number;
}

export interface ScoreDiagnostics extends DiagnosticsBucket {
  score: number;
}

export interface DirectionDiagnostics extends DiagnosticsBucket {
  direction: string;
}

export interface VolatilityDiagnostics extends DiagnosticsBucket {
  bucket: string;
}

export interface CountDiagnostics {
  label: string;
  count: number;
}

export interface AnalyticsDiagnostics {
  total_predictions: number;
  total_skips: number;
  total_directional_resolved: number;
  total_directional_open: number;
  by_score: ScoreDiagnostics[];
  by_direction: DirectionDiagnostics[];
  by_volatility: VolatilityDiagnostics[];
  mistake_categories: CountDiagnostics[];
  failure_reason_tags: CountDiagnostics[];
}

export interface StrategyExperiment {
  id: number;
  round_id: number;
  created_at: string;
  strategy_name: string;
  prediction: Direction;
  confidence: number;
  score: number;
  features_json: string;
  reason: string;
  actual_result: RoundResult | "";
  pnl: number;
  was_correct: boolean | null;
  paper_market_slug?: string;
  paper_fill_status?: string;
  paper_entry_price?: number | null;
  paper_effective_entry_price?: number | null;
  paper_shares?: number | null;
  paper_cost?: number | null;
  paper_payout?: number | null;
  paper_pnl?: number | null;
  paper_reason?: string;
}
