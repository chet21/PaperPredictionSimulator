import { useEffect, useState } from "react";
import api from "../api/client";
import type { TradeExecution } from "../types";

export default function TradeExecutionsPage() {
  const [items, setItems] = useState<TradeExecution[]>([]);

  useEffect(() => {
    api.getTradeExecutions(100).then((res) => setItems(res.data)).catch(console.error);
  }, []);

  return (
    <section className="rounded-xl border border-slate-700 bg-panel p-4">
      <h2 className="mb-4 text-lg font-medium">Trade Executions</h2>
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-slate-400">
              <th>Time</th>
              <th>Status</th>
              <th>Mode</th>
              <th>Source</th>
              <th>Strategy</th>
              <th>Round</th>
              <th>Prediction</th>
              <th>Amount</th>
              <th>Max Price</th>
              <th>Market</th>
              <th>Token</th>
              <th>Reason</th>
              <th>Error</th>
            </tr>
          </thead>
          <tbody>
            {items.map((item) => (
              <tr key={item.id} className="border-t border-slate-800 align-top">
                <td>{new Date(item.created_at).toLocaleString()}</td>
                <td className={statusClass(item.status)}>{item.status}</td>
                <td>{item.mode}</td>
                <td>{item.source}</td>
                <td className="max-w-xs truncate">{item.strategy_name}</td>
                <td>{item.round_id}</td>
                <td>{formatTradePrediction(item)}</td>
                <td>{item.amount.toFixed(2)}</td>
                <td>{typeof item.max_price === "number" ? item.max_price.toFixed(4) : "-"}</td>
                <td className="max-w-xs truncate">{item.market_slug || "-"}</td>
                <td className="max-w-xs truncate">{item.token_id || "-"}</td>
                <td className="max-w-md whitespace-pre-wrap text-xs text-slate-300">{item.reason}</td>
                <td className="max-w-md whitespace-pre-wrap text-xs text-bad">{item.error || "-"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

function statusClass(status: string) {
  if (status === "dry_run" || status === "submitted" || status === "matched") return "text-good";
  if (status === "blocked" || status === "skipped" || status === "disabled") return "text-amber-300";
  if (status === "error") return "text-bad";
  return "text-slate-300";
}

function formatTradePrediction(item: TradeExecution) {
  if (item.prediction === "SKIP") {
    return "SKIP";
  }
  return `${item.side} ${item.prediction}`;
}
