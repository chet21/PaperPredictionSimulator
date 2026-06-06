import { useEffect, useMemo, useState } from "react";
import api from "../api/client";
import type { AnalyticsDiagnostics, AnalyticsSummary, Direction, StrategyConfig, StrategyExperiment } from "../types";

type StrategyKey =
  | "baseline_abs2"
  | "asym_up2_down1"
  | "hard_vol_guard_up2_down1"
  | "state_transition_trap_v1"
  | "session_router_v1"
  | "precision_ensemble_v1";
type DiagnosisStatus = "good" | "watch" | "cooldown" | "collecting";

interface WindowStats {
  key: StrategyKey;
  trades: number;
  wins: number;
  pnl: number;
  paperEntries: number;
  paperWins: number;
  paperLosses: number;
  paperPnl: number;
  avgEntryPrice: number;
  waiting: number;
}

interface DiagnosisRow {
  key: StrategyKey;
  recent: WindowStats;
  medium: WindowStats;
  long: WindowStats;
  status: DiagnosisStatus;
  reason: string;
}

const strategyOrder: StrategyKey[] = [
  "baseline_abs2",
  "asym_up2_down1",
  "hard_vol_guard_up2_down1",
  "state_transition_trap_v1",
  "session_router_v1",
  "precision_ensemble_v1"
];

export default function AnalyticsPage() {
  const [summary, setSummary] = useState<AnalyticsSummary | null>(null);
  const [diagnostics, setDiagnostics] = useState<AnalyticsDiagnostics | null>(null);
  const [config, setConfig] = useState<StrategyConfig | null>(null);
  const [experiments, setExperiments] = useState<StrategyExperiment[]>([]);

  useEffect(() => {
    Promise.all([api.getAnalyticsSummary(), api.getAnalyticsDiagnostics(), api.getStrategyConfig(), api.getStrategyExperiments(500, 0)])
      .then(([summaryRes, diagnosticsRes, configRes, experimentsRes]) => {
        setSummary(summaryRes.data);
        setDiagnostics(diagnosticsRes.data);
        setConfig(configRes.data);
        setExperiments(experimentsRes.data);
      })
      .catch(console.error);
  }, []);

  const diagnosis = useMemo(() => buildDiagnosis(experiments), [experiments]);
  const marketVerdict = useMemo(() => buildMarketVerdict(diagnosis), [diagnosis]);
  const bestRecent = useMemo(() => bestByPaperPnl(diagnosis), [diagnosis]);
  const worstRecent = useMemo(() => worstByPaperPnl(diagnosis), [diagnosis]);

  if (!summary || !diagnostics || !config || diagnosis.length === 0) {
    return <div>Loading daily diagnosis...</div>;
  }

  return (
    <div className="space-y-4">
      <section className="rounded-xl border border-slate-700 bg-panel p-4">
        <h2 className="text-lg font-medium">Daily Diagnosis</h2>
        <p className="mt-1 text-sm text-slate-400">
          Practical view for deciding which shadows deserve trust now. Uses the latest stored shadow history; paper-only, no real execution.
        </p>
      </section>

      <section className="grid gap-4 md:grid-cols-4">
        <Card label="Market Mode" value={marketVerdict.title} tone={marketVerdict.tone} subValue={marketVerdict.detail} />
        <Card label="Best Recent Shadow" value={bestRecent ? bestRecent.key : "-"} tone="good" subValue={bestRecent ? `50r paper ${formatPnl(bestRecent.recent.paperPnl)}` : "-"} />
        <Card label="Worst Recent Shadow" value={worstRecent ? worstRecent.key : "-"} tone="bad" subValue={worstRecent ? `50r paper ${formatPnl(worstRecent.recent.paperPnl)}` : "-"} />
        <Card
          label="Active Config"
          value={`min ${config.min_confidence.toFixed(2)} · target x${config.paper_target_coefficient.toFixed(2)}`}
          subValue={`paper $${config.paper_entry_amount.toFixed(2)} · trailing ${config.paper_trail_after_target ? "on" : "off"}`}
        />
      </section>

      <section className="grid gap-4 md:grid-cols-3">
        <Card label="Main Strategy Win Rate" value={`${(summary.win_rate * 100).toFixed(1)}%`} subValue={`balance ${summary.virtual_balance.toFixed(2)} · DD ${summary.max_drawdown.toFixed(2)}`} />
        <Card label="UP / DOWN Accuracy" value={`${(summary.up_accuracy * 100).toFixed(1)}% / ${(summary.down_accuracy * 100).toFixed(1)}%`} />
        <Card
          label="Resolved / Open"
          value={`${diagnostics.total_directional_resolved} / ${diagnostics.total_directional_open}`}
          subValue={`skips ${diagnostics.total_skips}`}
        />
      </section>

      <section className="rounded-xl border border-slate-700 bg-panel p-4">
        <h3 className="mb-3 text-lg font-medium">Shadow Health Matrix</h3>
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-slate-400">
                <th>Shadow</th>
                <th>Recommendation</th>
                <th>50 Rounds</th>
                <th>100 Rounds</th>
                <th>200 Rounds</th>
                <th>Paper Breakeven</th>
                <th>Reason</th>
              </tr>
            </thead>
            <tbody>
              {diagnosis.map((row) => (
                <tr key={row.key} className="border-t border-slate-800 align-top">
                  <td className="font-medium text-slate-200">{row.key}</td>
                  <td className={statusClass(row.status)}>{statusLabel(row.status)}</td>
                  <td>{renderWindow(row.recent)}</td>
                  <td>{renderWindow(row.medium)}</td>
                  <td>{renderWindow(row.long)}</td>
                  <td>
                    <div>{row.recent.avgEntryPrice > 0 ? `${(row.recent.avgEntryPrice * 100).toFixed(1)}% WR needed` : "-"}</div>
                    <div className="text-xs text-slate-500">avg entry {row.recent.avgEntryPrice > 0 ? row.recent.avgEntryPrice.toFixed(3) : "-"}</div>
                  </td>
                  <td className="max-w-md text-xs text-slate-400">{row.reason}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      <section className="grid gap-4 md:grid-cols-2">
        <section className="rounded-xl border border-slate-700 bg-panel p-4">
          <h3 className="mb-3 text-lg font-medium">Directional Bias</h3>
          <div className="space-y-2">
            {diagnostics.by_direction.map((item) => (
              <div key={item.direction} className="flex items-center justify-between rounded-md border border-slate-800 bg-slate-950/40 p-3 text-sm">
                <span>{item.direction}</span>
                <span className={item.win_rate >= 0.5 ? "text-good" : "text-bad"}>
                  {item.total} trades · {(item.win_rate * 100).toFixed(1)}%
                </span>
              </div>
            ))}
          </div>
        </section>

        <section className="rounded-xl border border-slate-700 bg-panel p-4">
          <h3 className="mb-3 text-lg font-medium">Failure Tags</h3>
          <div className="space-y-2">
            {diagnostics.failure_reason_tags.slice(0, 6).map((item) => (
              <div key={item.label} className="flex items-center justify-between rounded-md border border-slate-800 bg-slate-950/40 p-3 text-sm">
                <span className="text-slate-300">{item.label}</span>
                <span className="text-slate-400">{item.count}</span>
              </div>
            ))}
            {diagnostics.failure_reason_tags.length === 0 && <div className="text-sm text-slate-500">No failure tags yet.</div>}
          </div>
        </section>
      </section>
    </div>
  );
}

function buildDiagnosis(items: StrategyExperiment[]): DiagnosisRow[] {
  const recent = buildWindowStats(items, 50);
  const medium = buildWindowStats(items, 100);
  const long = buildWindowStats(items, 200);

  return strategyOrder.map((key) => {
    const row: DiagnosisRow = {
      key,
      recent: recent[key],
      medium: medium[key],
      long: long[key],
      status: "watch",
      reason: ""
    };
    return classifyRow(row);
  });
}

function buildWindowStats(items: StrategyExperiment[], roundWindow: number): Record<StrategyKey, WindowStats> {
  const roundIDs = Array.from(new Set(items.map((item) => item.round_id)))
    .sort((a, b) => b - a)
    .slice(0, roundWindow);
  const selected = new Set(roundIDs);
  const result = Object.fromEntries(strategyOrder.map((key) => [key, emptyStats(key)])) as Record<StrategyKey, WindowStats>;

  for (const item of items) {
    if (!selected.has(item.round_id) || !isStrategyKey(item.strategy_name)) {
      continue;
    }
    const stats = result[item.strategy_name];

    if (item.paper_fill_status === "waiting_target" || item.paper_fill_status === "trailing_target") {
      stats.waiting += 1;
    }
    if (item.paper_fill_status === "filled") {
      stats.paperEntries += 1;
      if (typeof item.paper_effective_entry_price === "number") {
        stats.avgEntryPrice += item.paper_effective_entry_price;
      }
    }
    if (typeof item.paper_pnl === "number") {
      stats.paperPnl += item.paper_pnl;
      if (item.paper_pnl > 0) {
        stats.paperWins += 1;
      } else if (item.paper_pnl < 0) {
        stats.paperLosses += 1;
      }
    }
    if (!item.actual_result || item.prediction === "SKIP") {
      continue;
    }
    stats.trades += 1;
    stats.pnl += item.pnl;
    if (item.was_correct === true) {
      stats.wins += 1;
    }
  }

  for (const key of strategyOrder) {
    if (result[key].paperEntries > 0) {
      result[key].avgEntryPrice = result[key].avgEntryPrice / result[key].paperEntries;
    }
  }

  return result;
}

function classifyRow(row: DiagnosisRow): DiagnosisRow {
  const recentPaperWinRate = ratio(row.recent.paperWins, row.recent.paperWins + row.recent.paperLosses);
  const recentSelfWinRate = ratio(row.recent.wins, row.recent.trades);
  const mediumPaperExpectancy = ratio(row.medium.paperPnl, Math.max(row.medium.paperEntries, 1));
  const longPaperExpectancy = ratio(row.long.paperPnl, Math.max(row.long.paperEntries, 1));
  const breakeven = row.recent.avgEntryPrice || 0.5;

  if (row.recent.trades < 5 && row.recent.paperEntries < 5) {
    return { ...row, status: "collecting", reason: "Not enough recent directional/paper samples for a confident decision." };
  }
  if (row.recent.paperEntries >= 5 && row.recent.paperPnl < 0 && recentPaperWinRate < breakeven) {
    return {
      ...row,
      status: "cooldown",
      reason: `Recent paper win rate ${(recentPaperWinRate * 100).toFixed(1)}% is below breakeven ${(breakeven * 100).toFixed(1)}%, with negative 50-round paper PnL.`
    };
  }
  if (row.recent.pnl < 0 && recentSelfWinRate < 0.45) {
    return { ...row, status: "cooldown", reason: `Recent self win rate ${(recentSelfWinRate * 100).toFixed(1)}% is below 45% and normal PnL is negative.` };
  }
  if (row.recent.paperPnl > 0 && mediumPaperExpectancy >= 0 && longPaperExpectancy >= 0) {
    return { ...row, status: "good", reason: "Recent, medium, and long paper expectancy are non-negative." };
  }
  if (row.recent.paperPnl > 0 && recentPaperWinRate >= breakeven) {
    return { ...row, status: "good", reason: "Recent paper result is positive and win rate clears current breakeven." };
  }
  return { ...row, status: "watch", reason: "Mixed signal. Do not promote or disable automatically without more confirmation." };
}

function emptyStats(key: StrategyKey): WindowStats {
  return {
    key,
    trades: 0,
    wins: 0,
    pnl: 0,
    paperEntries: 0,
    paperWins: 0,
    paperLosses: 0,
    paperPnl: 0,
    avgEntryPrice: 0,
    waiting: 0
  };
}

function renderWindow(stats: WindowStats) {
  const winRate = stats.trades > 0 ? `${((stats.wins / stats.trades) * 100).toFixed(1)}%` : "-";
  const paperWinRate = stats.paperWins + stats.paperLosses > 0 ? `${((stats.paperWins / (stats.paperWins + stats.paperLosses)) * 100).toFixed(1)}%` : "-";
  return (
    <div>
      <div>
        {stats.trades} trades · {winRate}
      </div>
      <div className={pnlClass(stats.pnl)}>pnl {formatPnl(stats.pnl)}</div>
      <div className={pnlClass(stats.paperPnl)}>
        paper {formatPnl(stats.paperPnl)} · {paperWinRate}
      </div>
      {stats.waiting > 0 && <div className="text-xs text-slate-500">waiting {stats.waiting}</div>}
    </div>
  );
}

function buildMarketVerdict(rows: DiagnosisRow[]): { title: string; detail: string; tone?: "good" | "bad" | "warn" } {
  const cooldowns = rows.filter((row) => row.status === "cooldown").length;
  const goods = rows.filter((row) => row.status === "good").length;
  const recentPaperSum = rows.reduce((sum, row) => sum + row.recent.paperPnl, 0);

  if (cooldowns >= 3 || recentPaperSum < 0) {
    return { title: "Toxic / Defensive", detail: `${cooldowns} shadows in cooldown territory · 50r paper ${formatPnl(recentPaperSum)}`, tone: "bad" };
  }
  if (goods >= 2 && recentPaperSum > 0) {
    return { title: "Tradable", detail: `${goods} shadows look healthy · 50r paper ${formatPnl(recentPaperSum)}`, tone: "good" };
  }
  return { title: "Mixed", detail: `50r paper ${formatPnl(recentPaperSum)} · wait for clearer agreement`, tone: "warn" };
}

function bestByPaperPnl(rows: DiagnosisRow[]): DiagnosisRow | null {
  return rows.length ? rows.slice().sort((a, b) => b.recent.paperPnl - a.recent.paperPnl)[0] : null;
}

function worstByPaperPnl(rows: DiagnosisRow[]): DiagnosisRow | null {
  return rows.length ? rows.slice().sort((a, b) => a.recent.paperPnl - b.recent.paperPnl)[0] : null;
}

function isStrategyKey(value: string): value is StrategyKey {
  return strategyOrder.includes(value as StrategyKey);
}

function ratio(value: number, total: number): number {
  return total > 0 ? value / total : 0;
}

function formatPnl(value: number): string {
  return value > 0 ? `+${value.toFixed(2)}` : value.toFixed(2);
}

function statusLabel(status: DiagnosisStatus): string {
  if (status === "good") {
    return "GOOD";
  }
  if (status === "cooldown") {
    return "COOLDOWN";
  }
  if (status === "collecting") {
    return "COLLECTING";
  }
  return "WATCH";
}

function statusClass(status: DiagnosisStatus): string {
  if (status === "good") {
    return "font-medium text-good";
  }
  if (status === "cooldown") {
    return "font-medium text-bad";
  }
  if (status === "collecting") {
    return "font-medium text-slate-400";
  }
  return "font-medium text-amber-300";
}

function pnlClass(value: number): string {
  if (value > 0) {
    return "text-good";
  }
  if (value < 0) {
    return "text-bad";
  }
  return "text-slate-300";
}

function Card({ label, value, subValue, tone }: { label: string; value: string; subValue?: string; tone?: "good" | "bad" | "warn" }) {
  const toneClass = tone === "good" ? "text-good" : tone === "bad" ? "text-bad" : tone === "warn" ? "text-amber-300" : "text-slate-100";
  return (
    <div className="rounded-xl border border-slate-700 bg-panel p-4">
      <p className="text-xs uppercase tracking-wide text-slate-400">{label}</p>
      <p className={`mt-2 text-xl font-semibold ${toneClass}`}>{value}</p>
      {subValue && <p className="mt-1 text-xs text-slate-500">{subValue}</p>}
    </div>
  );
}
