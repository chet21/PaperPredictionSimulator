import { useCallback, useEffect, useMemo, useState } from "react";
import api from "../api/client";
import { useWs } from "../hooks/useWs";
import type { Direction, RoundResult, StrategyExperiment, TradeExecution } from "../types";
import { formatCoefficient } from "../utils/polymarketFormat";

type StrategyKey =
  | "baseline_abs2"
  | "asym_up2_down1"
  | "hard_vol_guard_up2_down1"
  | "state_transition_trap_v1"
  | "session_router_v1"
  | "precision_ensemble_v1";

interface ShadowWeights {
  baseline_abs2: number;
  asym_up2_down1: number;
  hard_vol_guard_up2_down1: number;
  state_transition_trap_v1: number;
  session_router_v1: number;
  precision_ensemble_v1: number;
}

interface RoundRow {
  roundID: number;
  createdAt: string;
  actualResult: RoundResult | "";
  byStrategy: Partial<Record<StrategyKey, StrategyExperiment>>;
}

interface CrossCheckStats {
  key: StrategyKey;
  trades: number;
  wins: number;
  pnl: number;
  paperEntries: number;
  paperPnl: number;
  peerAgreeTrades: number;
  peerAgreeWins: number;
  peerDisagreeTrades: number;
  peerDisagreeWins: number;
  neighborChecks: number;
  neighborAgreements: number;
  soloTrades: number;
  soloWins: number;
}

const strategyOrder: StrategyKey[] = [
  "baseline_abs2",
  "asym_up2_down1",
  "hard_vol_guard_up2_down1",
  "state_transition_trap_v1",
  "session_router_v1",
  "precision_ensemble_v1"
];
const emulatedStrategyOrder: StrategyKey[] = strategyOrder.filter((key) => key !== "precision_ensemble_v1");
const pageSizeOptions = [50, 100, 500] as const;
type PageSize = (typeof pageSizeOptions)[number];

export default function AnalyzersLabPage() {
  const [items, setItems] = useState<StrategyExperiment[]>([]);
  const [tradeExecutions, setTradeExecutions] = useState<TradeExecution[]>([]);
  const [virtualAmount, setVirtualAmount] = useState<number>(10);
  const [pageSize, setPageSize] = useState<PageSize>(50);
  const [page, setPage] = useState(0);
  const [signalsOnly, setSignalsOnly] = useState(true);
  const [hasNextPage, setHasNextPage] = useState(false);
  const [weights, setWeights] = useState<ShadowWeights>({
    baseline_abs2: 1,
    asym_up2_down1: 1,
    hard_vol_guard_up2_down1: 1,
    state_transition_trap_v1: 1,
    session_router_v1: 1,
    precision_ensemble_v1: 1
  });

  const load = useCallback(async () => {
    const [experimentsRes, strategyConfigRes, executionsRes] = await Promise.all([
      api.getStrategyExperiments(pageSize + 1, page * pageSize, signalsOnly),
      api.getStrategyConfig(),
      api.getTradeExecutions(300)
    ]);
    const paged = trimExperimentsToRoundLimit(experimentsRes.data, pageSize);
    setItems(paged.items);
    setTradeExecutions(executionsRes.data);
    setHasNextPage(paged.hasNext);
    setVirtualAmount(strategyConfigRes.data.virtual_amount);
    setWeights({
      baseline_abs2: strategyConfigRes.data.shadow_weight_baseline,
      asym_up2_down1: strategyConfigRes.data.shadow_weight_asymmetric,
      hard_vol_guard_up2_down1: strategyConfigRes.data.shadow_weight_hard_vol_guard,
      state_transition_trap_v1: strategyConfigRes.data.shadow_weight_state_transition,
      session_router_v1: 1,
      precision_ensemble_v1: 1
    });
  }, [page, pageSize, signalsOnly]);

  useEffect(() => {
    void load();
  }, [load]);

  useWs(
    useCallback(
      (evt) => {
        if (
          evt.event === "round_started" ||
          evt.event === "round_closed" ||
          evt.event === "prediction_created" ||
          evt.event === "analytics_updated" ||
          evt.event === "trade_execution_created"
        ) {
          void load();
        }
      },
      [load]
    )
  );

  const rows = useMemo(() => {
    const grouped = new Map<number, RoundRow>();
    for (const exp of items) {
      const key = exp.round_id;
      if (!grouped.has(key)) {
        grouped.set(key, {
          roundID: exp.round_id,
          createdAt: exp.created_at,
          actualResult: exp.actual_result || "",
          byStrategy: {}
        });
      }
      const row = grouped.get(key)!;
      row.actualResult = row.actualResult || exp.actual_result || "";
      row.createdAt = exp.created_at;
      if (isStrategyKey(exp.strategy_name)) {
        row.byStrategy[exp.strategy_name] = exp;
      }
    }

    return Array.from(grouped.values()).sort((a, b) => b.roundID - a.roundID);
  }, [items]);

  const strategySummary = useMemo(() => {
    const result: Record<StrategyKey, { trades: number; wins: number; losses: number; pnl: number; paperEntries: number; paperPnl: number }> = {
      baseline_abs2: { trades: 0, wins: 0, losses: 0, pnl: 0, paperEntries: 0, paperPnl: 0 },
      asym_up2_down1: { trades: 0, wins: 0, losses: 0, pnl: 0, paperEntries: 0, paperPnl: 0 },
      hard_vol_guard_up2_down1: { trades: 0, wins: 0, losses: 0, pnl: 0, paperEntries: 0, paperPnl: 0 },
      state_transition_trap_v1: { trades: 0, wins: 0, losses: 0, pnl: 0, paperEntries: 0, paperPnl: 0 },
      session_router_v1: { trades: 0, wins: 0, losses: 0, pnl: 0, paperEntries: 0, paperPnl: 0 },
      precision_ensemble_v1: { trades: 0, wins: 0, losses: 0, pnl: 0, paperEntries: 0, paperPnl: 0 }
    };

    for (const item of items) {
      if (!isStrategyKey(item.strategy_name)) {
        continue;
      }
      if (item.paper_fill_status === "filled") {
        result[item.strategy_name].paperEntries += 1;
      }
      if (typeof item.paper_pnl === "number") {
        result[item.strategy_name].paperPnl += item.paper_pnl;
      }
      if (!item.actual_result || item.prediction === "SKIP") {
        continue;
      }
      result[item.strategy_name].trades += 1;
      result[item.strategy_name].pnl += item.pnl;
      if (item.was_correct === true) {
        result[item.strategy_name].wins += 1;
      } else if (item.was_correct === false) {
        result[item.strategy_name].losses += 1;
      }
    }

    return result;
  }, [items]);

  const crossCheckStats = useMemo(() => buildCrossCheckStats(rows), [rows]);
  const executionsByExperiment = useMemo(() => {
    const result = new Map<number, TradeExecution>();
    for (const execution of tradeExecutions) {
      if (execution.source !== "shadow" || typeof execution.experiment_id !== "number") {
        continue;
      }
      if (!result.has(execution.experiment_id)) {
        result.set(execution.experiment_id, execution);
      }
    }
    return result;
  }, [tradeExecutions]);

  return (
    <section className="rounded-xl border border-slate-700 bg-panel p-4">
      <h2 className="mb-2 text-lg font-medium">Analyzers Lab</h2>
      <p className="mb-4 text-sm text-slate-300">Analyzer signals per round + emulated ensemble decision + factual round result.</p>

      <div className="mb-4 grid gap-3 md:grid-cols-2 xl:grid-cols-6">
        {strategyOrder.map((key) => {
          const stats = strategySummary[key];
          const winRate = stats.trades > 0 ? (stats.wins / stats.trades) * 100 : 0;
          return (
            <div key={key} className="rounded-lg border border-slate-700 bg-slate-900/50 p-3">
              <div className="text-sm font-medium">{key}</div>
              <div className="mt-1 text-xs text-slate-400">
                trades: {stats.trades} | wins: {stats.wins} | losses: {stats.losses}
              </div>
              <div className="text-xs text-slate-400">win rate: {winRate.toFixed(2)}%</div>
              <div className={pnlClass(stats.pnl)}>pnl: {formatPnl(stats.pnl)}</div>
              <div className="mt-1 text-xs text-slate-400">paper entries: {stats.paperEntries}</div>
              <div className={`text-xs ${pnlClass(stats.paperPnl)}`}>paper pnl: {formatPnl(stats.paperPnl)}</div>
            </div>
          );
        })}
      </div>

      <div className="mb-4 rounded-lg border border-slate-800 bg-slate-950/40 p-3">
        <div className="mb-1 font-medium text-slate-200">Shadow Cross-Check</div>
        <p className="mb-3 text-xs text-slate-500">
          Visible page only. Compares each shadow against itself, peer majority, and neighboring shadows on the same rounds.
        </p>
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-6">
          {crossCheckStats.map((stats) => (
            <div key={stats.key} className="rounded-md border border-slate-800 bg-slate-900/60 p-3 text-xs">
              <div className="mb-1 text-sm font-medium text-slate-200">{stats.key}</div>
              <div className="text-slate-400">
                self: {stats.trades} trades · {formatPercent(stats.wins, stats.trades)}
              </div>
              <div className={pnlClass(stats.pnl)}>self pnl: {formatPnl(stats.pnl)}</div>
              <div className="mt-2 text-slate-400">
                with peers: {stats.peerAgreeTrades} · {formatPercent(stats.peerAgreeWins, stats.peerAgreeTrades)}
              </div>
              <div className="text-slate-400">
                vs majority: {stats.peerDisagreeTrades} · {formatPercent(stats.peerDisagreeWins, stats.peerDisagreeTrades)}
              </div>
              <div className="text-slate-400">
                neighbor agree: {formatPercent(stats.neighborAgreements, stats.neighborChecks)}
              </div>
              <div className="text-slate-400">
                solo calls: {stats.soloTrades} · {formatPercent(stats.soloWins, stats.soloTrades)}
              </div>
              <div className={pnlClass(stats.paperPnl)}>paper pnl: {formatPnl(stats.paperPnl)}</div>
              <div className={`mt-2 font-medium ${recommendationClass(stats)}`}>{recommendationFor(stats)}</div>
            </div>
          ))}
        </div>
      </div>

      <div className="mb-3 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-slate-800 bg-slate-950/40 p-3 text-sm">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-slate-400">Rounds per page</span>
          {pageSizeOptions.map((size) => (
            <button
              key={size}
              className={`rounded-md px-3 py-1 font-medium ${
                pageSize === size ? "bg-accent text-slate-950" : "border border-slate-700 bg-slate-900 text-slate-300 hover:border-slate-500"
              }`}
              type="button"
              onClick={() => {
                setPageSize(size);
                setPage(0);
              }}
            >
              {size}
            </button>
          ))}
          <label className="ml-0 flex items-center gap-2 rounded-md border border-slate-700 bg-slate-900 px-3 py-1 text-slate-300 md:ml-3">
            <input
              className="h-4 w-4 accent-cyan-300"
              type="checkbox"
              checked={signalsOnly}
              onChange={(event) => {
                setSignalsOnly(event.target.checked);
                setPage(0);
              }}
            />
            <span>Only rounds with entry signal</span>
          </label>
        </div>
        <div className="flex items-center gap-3">
          <span className="text-slate-400">
            Page {page + 1} · {rows.length} rounds
          </span>
          <button
            className="rounded-md border border-slate-700 px-3 py-1 text-slate-300 disabled:cursor-not-allowed disabled:opacity-40"
            type="button"
            disabled={page === 0}
            onClick={() => setPage((value) => Math.max(0, value - 1))}
          >
            Previous
          </button>
          <button
            className="rounded-md border border-slate-700 px-3 py-1 text-slate-300 disabled:cursor-not-allowed disabled:opacity-40"
            type="button"
            disabled={!hasNextPage}
            onClick={() => setPage((value) => value + 1)}
          >
            Next
          </button>
        </div>
      </div>

      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-slate-400">
              <th>Round</th>
              <th>Baseline</th>
              <th>Asymmetric</th>
              <th>Hard Vol Guard</th>
              <th>State Transition Trap</th>
              <th>Session Router</th>
              <th>Precision Ensemble</th>
              <th>Emulated Decision</th>
              <th>Result (Fact)</th>
              <th>Emulated PnL</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => {
              const emulatedDecision = deriveEmulatedDecision(row.byStrategy, weights);
              const emulatedPnl = calculateEmulatedPnL(emulatedDecision, row.actualResult, virtualAmount);

              return (
                <tr key={row.roundID} className="border-t border-slate-800 align-top">
                  <td>
                    <div>#{row.roundID}</div>
                    <div className="text-xs text-slate-500">{new Date(row.createdAt).toLocaleString()}</div>
                  </td>
                  <td>{renderStrategyCell(row.byStrategy.baseline_abs2, virtualAmount, executionsByExperiment)}</td>
                  <td>{renderStrategyCell(row.byStrategy.asym_up2_down1, virtualAmount, executionsByExperiment)}</td>
                  <td>{renderStrategyCell(row.byStrategy.hard_vol_guard_up2_down1, virtualAmount, executionsByExperiment)}</td>
                  <td>{renderStrategyCell(row.byStrategy.state_transition_trap_v1, virtualAmount, executionsByExperiment)}</td>
                  <td>{renderStrategyCell(row.byStrategy.session_router_v1, virtualAmount, executionsByExperiment)}</td>
                  <td>{renderStrategyCell(row.byStrategy.precision_ensemble_v1, virtualAmount, executionsByExperiment)}</td>
                  <td className={directionClass(emulatedDecision)}>{emulatedDecision}</td>
                  <td className={resultClass(row.actualResult)}>{row.actualResult || "OPEN"}</td>
                  <td className={pnlClass(emulatedPnl)}>{formatPnl(emulatedPnl)}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </section>
  );
}

function isStrategyKey(value: string): value is StrategyKey {
  return (
    value === "baseline_abs2" ||
    value === "asym_up2_down1" ||
    value === "hard_vol_guard_up2_down1" ||
    value === "state_transition_trap_v1" ||
    value === "session_router_v1" ||
    value === "precision_ensemble_v1"
  );
}

function trimExperimentsToRoundLimit(items: StrategyExperiment[], roundLimit: number): { items: StrategyExperiment[]; hasNext: boolean } {
  const selectedRoundIDs = new Set<number>();
  const overflowRoundIDs = new Set<number>();

  for (const item of items) {
    if (selectedRoundIDs.has(item.round_id) || overflowRoundIDs.has(item.round_id)) {
      continue;
    }
    if (selectedRoundIDs.size < roundLimit) {
      selectedRoundIDs.add(item.round_id);
    } else {
      overflowRoundIDs.add(item.round_id);
    }
  }

  return {
    items: items.filter((item) => selectedRoundIDs.has(item.round_id)),
    hasNext: overflowRoundIDs.size > 0
  };
}

function buildCrossCheckStats(rows: RoundRow[]): CrossCheckStats[] {
  const result: Record<StrategyKey, CrossCheckStats> = {
    baseline_abs2: emptyCrossCheckStats("baseline_abs2"),
    asym_up2_down1: emptyCrossCheckStats("asym_up2_down1"),
    hard_vol_guard_up2_down1: emptyCrossCheckStats("hard_vol_guard_up2_down1"),
    state_transition_trap_v1: emptyCrossCheckStats("state_transition_trap_v1"),
    session_router_v1: emptyCrossCheckStats("session_router_v1"),
    precision_ensemble_v1: emptyCrossCheckStats("precision_ensemble_v1")
  };

  for (const row of rows) {
    if (!row.actualResult) {
      continue;
    }

    for (const key of strategyOrder) {
      const exp = row.byStrategy[key];
      if (!exp) {
        continue;
      }

      if (exp.paper_fill_status === "filled") {
        result[key].paperEntries += 1;
      }
      if (typeof exp.paper_pnl === "number") {
        result[key].paperPnl += exp.paper_pnl;
      }

      if (!isDirectional(exp.prediction)) {
        continue;
      }

      const won = exp.was_correct === true;
      result[key].trades += 1;
      result[key].pnl += exp.pnl;
      if (won) {
        result[key].wins += 1;
      }

      const peers = strategyOrder
        .filter((peerKey) => peerKey !== key)
        .map((peerKey) => row.byStrategy[peerKey])
        .filter((peer): peer is StrategyExperiment => peer !== undefined && isDirectional(peer.prediction));
      const samePeerCount = peers.filter((peer) => peer.prediction === exp.prediction).length;
      const peerMajority = majorityDirection(peers.map((peer) => peer.prediction));

      if (peerMajority && exp.prediction === peerMajority) {
        result[key].peerAgreeTrades += 1;
        if (won) {
          result[key].peerAgreeWins += 1;
        }
      } else if (peerMajority && exp.prediction !== peerMajority) {
        result[key].peerDisagreeTrades += 1;
        if (won) {
          result[key].peerDisagreeWins += 1;
        }
      }

      if (peers.length > 0 && samePeerCount === 0) {
        result[key].soloTrades += 1;
        if (won) {
          result[key].soloWins += 1;
        }
      }

      for (const neighborKey of neighborKeysFor(key)) {
        const neighbor = row.byStrategy[neighborKey];
        if (!neighbor || !isDirectional(neighbor.prediction)) {
          continue;
        }
        result[key].neighborChecks += 1;
        if (neighbor.prediction === exp.prediction) {
          result[key].neighborAgreements += 1;
        }
      }
    }
  }

  return strategyOrder.map((key) => result[key]);
}

function emptyCrossCheckStats(key: StrategyKey): CrossCheckStats {
  return {
    key,
    trades: 0,
    wins: 0,
    pnl: 0,
    paperEntries: 0,
    paperPnl: 0,
    peerAgreeTrades: 0,
    peerAgreeWins: 0,
    peerDisagreeTrades: 0,
    peerDisagreeWins: 0,
    neighborChecks: 0,
    neighborAgreements: 0,
    soloTrades: 0,
    soloWins: 0
  };
}

function isDirectional(direction: Direction): direction is "UP" | "DOWN" {
  return direction === "UP" || direction === "DOWN";
}

function majorityDirection(directions: Direction[]): Direction | null {
  let up = 0;
  let down = 0;
  for (const direction of directions) {
    if (direction === "UP") {
      up += 1;
    } else if (direction === "DOWN") {
      down += 1;
    }
  }
  if (up > down) {
    return "UP";
  }
  if (down > up) {
    return "DOWN";
  }
  return null;
}

function neighborKeysFor(key: StrategyKey): StrategyKey[] {
  const index = strategyOrder.indexOf(key);
  return [strategyOrder[index - 1], strategyOrder[index + 1]].filter(Boolean) as StrategyKey[];
}

function renderStrategyCell(exp: StrategyExperiment | undefined, virtualAmount: number, executionsByExperiment: Map<number, TradeExecution>) {
  if (!exp) {
    return <span className="text-slate-500">-</span>;
  }
  const ownPnl = calculateEmulatedPnL(exp.prediction, exp.actual_result || "", virtualAmount);
  const ownResult = ownPnl === null ? "OPEN" : ownPnl > 0 ? "WIN" : ownPnl < 0 ? "LOSS" : "SKIP";
  const liveExecution = executionsByExperiment.get(exp.id);
  return (
    <div>
      <div className={directionClass(exp.prediction)}>{exp.prediction}</div>
      <div className="text-xs text-slate-500">s:{exp.score} c:{exp.confidence.toFixed(2)}</div>
      <div className="text-xs text-slate-400">fact: {ownResult}</div>
      <div className={`text-xs ${pnlClass(ownPnl)}`}>pnl: {formatPnl(ownPnl)}</div>
      <div className="mt-1 border-t border-slate-800 pt-1 text-xs text-slate-500">
        paper: <span className="uppercase">{exp.paper_fill_status || "-"}</span>
      </div>
      {(exp.paper_fill_status === "filled" || exp.paper_fill_status === "waiting_target" || exp.paper_fill_status === "trailing_target") && (
        <div className="text-xs text-slate-500">coef: {formatCoefficient(exp.paper_effective_entry_price)}</div>
      )}
      {liveExecution && (
        <div className="mt-1 border-t border-slate-800 pt-1 text-xs">
          <span className="text-slate-500">live: </span>
          <span className={liveStatusClass(liveExecution.status)}>{liveExecution.status.toUpperCase()}</span>
          {liveExecution.error && <div className="max-w-40 truncate text-red-300" title={liveExecution.error}>{liveExecution.error}</div>}
        </div>
      )}
    </div>
  );
}

function deriveEmulatedDecision(byStrategy: Partial<Record<StrategyKey, StrategyExperiment>>, weights: ShadowWeights): Direction {
  let weightedScore = 0;
  for (const key of emulatedStrategyOrder) {
    const prediction = byStrategy[key]?.prediction;
    if (!prediction) {
      continue;
    }
    const w = weights[key] ?? 1;
    if (prediction === "UP") {
      weightedScore += w;
    } else if (prediction === "DOWN") {
      weightedScore -= w;
    }
  }

  if (weightedScore >= 0.25) {
    return "UP";
  }
  if (weightedScore <= -0.25) {
    return "DOWN";
  }
  return "SKIP";
}

function calculateEmulatedPnL(decision: Direction, actualResult: RoundResult | "", amount: number): number | null {
  if (!actualResult) {
    return null;
  }
  if (decision === "SKIP") {
    return 0;
  }
  if (actualResult === "DRAW") {
    return -amount;
  }
  if ((decision === "UP" && actualResult === "UP") || (decision === "DOWN" && actualResult === "DOWN")) {
    return amount;
  }
  return -amount;
}

function formatPnl(value: number | null): string {
  if (value === null) {
    return "-";
  }
  return value > 0 ? `+${value.toFixed(2)}` : value.toFixed(2);
}

function liveStatusClass(status: string): string {
  if (status === "submitted" || status === "filled") {
    return "font-medium text-good";
  }
  if (status === "error") {
    return "font-medium text-red-300";
  }
  if (status === "blocked") {
    return "font-medium text-yellow-300";
  }
  if (status === "dry_run") {
    return "font-medium text-cyan-300";
  }
  return "font-medium text-slate-300";
}

function formatPercent(wins: number, total: number): string {
  if (total <= 0) {
    return "-";
  }
  return `${((wins / total) * 100).toFixed(1)}%`;
}

function recommendationFor(stats: CrossCheckStats): string {
  const selfWinRate = stats.trades > 0 ? stats.wins / stats.trades : 0;
  const peerAgreeWinRate = stats.peerAgreeTrades > 0 ? stats.peerAgreeWins / stats.peerAgreeTrades : 0;
  const peerDisagreeWinRate = stats.peerDisagreeTrades > 0 ? stats.peerDisagreeWins / stats.peerDisagreeTrades : 0;

  if (stats.trades < 5) {
    return "collecting data";
  }
  if (stats.peerDisagreeTrades >= 5 && peerDisagreeWinRate < 0.45) {
    return "avoid against peers";
  }
  if (stats.paperPnl < 0 && selfWinRate < 0.45) {
    return "cool down";
  }
  if (stats.peerAgreeTrades >= 5 && peerAgreeWinRate >= 0.55) {
    return "good with peers";
  }
  if (selfWinRate >= 0.52 && stats.paperPnl >= 0) {
    return "stable";
  }
  return "watch";
}

function recommendationClass(stats: CrossCheckStats): string {
  const recommendation = recommendationFor(stats);
  if (recommendation === "good with peers" || recommendation === "stable") {
    return "text-good";
  }
  if (recommendation === "avoid against peers" || recommendation === "cool down") {
    return "text-bad";
  }
  if (recommendation === "collecting data") {
    return "text-slate-400";
  }
  return "text-amber-300";
}

function directionClass(direction: Direction) {
  if (direction === "UP") {
    return "text-good";
  }
  if (direction === "DOWN") {
    return "text-bad";
  }
  return "text-slate-300";
}

function resultClass(result: RoundResult | "") {
  if (result === "UP") {
    return "text-good";
  }
  if (result === "DOWN") {
    return "text-bad";
  }
  return "text-slate-300";
}

function pnlClass(value: number | null) {
  if (value === null) {
    return "text-slate-400";
  }
  if (value > 0) {
    return "text-good";
  }
  if (value < 0) {
    return "text-bad";
  }
  return "text-slate-300";
}
