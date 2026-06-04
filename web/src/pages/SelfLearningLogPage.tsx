import { useEffect, useMemo, useState } from "react";
import api from "../api/client";
import type { AutoLearnEvent } from "../types";

export default function SelfLearningLogPage() {
  const [items, setItems] = useState<AutoLearnEvent[]>([]);

  useEffect(() => {
    api.getAutoLearnEvents(200).then((res) => setItems(res.data)).catch(console.error);
  }, []);

  const stats = useMemo(() => {
    let better = 0;
    let worse = 0;
    let neutral = 0;
    let pending = 0;
    for (const item of items) {
      if (item.outcome === "better") better++;
      if (item.outcome === "worse") worse++;
      if (item.outcome === "neutral") neutral++;
      if (item.outcome === "pending") pending++;
    }
    return { better, worse, neutral, pending };
  }, [items]);

  return (
    <section className="rounded-xl border border-slate-700 bg-panel p-4">
      <h2 className="mb-2 text-lg font-medium">Self-Learning Log</h2>
      <p className="mb-4 text-sm text-slate-300">Tracks auto-learning updates and evaluates if each change improved or worsened win rate after the next window.</p>

      <div className="mb-4 grid gap-3 md:grid-cols-4">
        <Stat label="Better" value={stats.better} className="text-good" />
        <Stat label="Worse" value={stats.worse} className="text-bad" />
        <Stat label="Neutral" value={stats.neutral} className="text-slate-200" />
        <Stat label="Pending" value={stats.pending} className="text-amber-300" />
      </div>

      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-slate-400">
              <th>Time</th>
              <th>Outcome</th>
              <th>Win Rate</th>
              <th>MIN_CONF</th>
              <th>Thresholds</th>
              <th>Weights</th>
              <th>Reason</th>
            </tr>
          </thead>
          <tbody>
            {items.map((item) => (
              <tr key={item.id} className="border-t border-slate-800 align-top">
                <td>{new Date(item.created_at).toLocaleString()}</td>
                <td className={outcomeClass(item.outcome)}>{item.outcome.toUpperCase()}</td>
                <td>
                  <div>before: {(item.baseline_win_rate * 100).toFixed(1)}% ({item.baseline_trades})</div>
                  <div>after: {(item.post_win_rate * 100).toFixed(1)}% ({item.post_trades}/{item.eval_window})</div>
                  <div className={deltaClass(item.outcome_win_rate_delta)}>delta: {(item.outcome_win_rate_delta * 100).toFixed(1)}%</div>
                </td>
                <td>
                  {item.old_min_confidence.toFixed(2)} → {item.new_min_confidence.toFixed(2)}
                </td>
                <td>
                  UP {item.old_active_up_threshold}→{item.new_active_up_threshold}
                  <br />
                  DOWN {item.old_active_down_threshold}→{item.new_active_down_threshold}
                </td>
                <td>
                  b {item.old_weight_baseline.toFixed(2)}→{item.new_weight_baseline.toFixed(2)}
                  <br />
                  a {item.old_weight_asymmetric.toFixed(2)}→{item.new_weight_asymmetric.toFixed(2)}
                  <br />
                  h {item.old_weight_hard_vol_guard.toFixed(2)}→{item.new_weight_hard_vol_guard.toFixed(2)}
                  <br />
                  s {item.old_weight_state_transition.toFixed(2)}→{item.new_weight_state_transition.toFixed(2)}
                </td>
                <td className="max-w-lg whitespace-pre-wrap text-xs text-slate-300">{item.reason}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

function Stat(props: { label: string; value: number; className: string }) {
  return (
    <div className="rounded-lg border border-slate-700 bg-slate-900/40 p-3">
      <div className="text-xs uppercase tracking-wide text-slate-400">{props.label}</div>
      <div className={`mt-1 text-lg font-semibold ${props.className}`}>{props.value}</div>
    </div>
  );
}

function outcomeClass(outcome: AutoLearnEvent["outcome"]) {
  if (outcome === "better") return "text-good";
  if (outcome === "worse") return "text-bad";
  if (outcome === "pending") return "text-amber-300";
  return "text-slate-300";
}

function deltaClass(delta: number) {
  if (delta > 0) return "text-good";
  if (delta < 0) return "text-bad";
  return "text-slate-300";
}
