import { useEffect, useMemo, useState } from "react";
import api from "../api/client";
import type { Prediction, Round } from "../types";
import { formatCoefficient, formatPaperWinProfit, formatPolymarketOutcome } from "../utils/polymarketFormat";

export default function PredictionsHistoryPage() {
  const [items, setItems] = useState<Prediction[]>([]);
  const [rounds, setRounds] = useState<Round[]>([]);
  const [paperEntryAmount, setPaperEntryAmount] = useState(1);

  useEffect(() => {
    api.getPredictions(100).then((r) => setItems(r.data)).catch(console.error);
    api.getRounds(200).then((r) => setRounds(r.data)).catch(console.error);
    api.getStrategyConfig().then((r) => setPaperEntryAmount(r.data.paper_entry_amount)).catch(console.error);
  }, []);

  const roundStatusByID = useMemo(() => {
    const result = new Map<number, Round["status"]>();
    for (const r of rounds) {
      result.set(r.id, r.status);
    }
    return result;
  }, [rounds]);

  const formatMaybeNumber = (value?: number | null, digits = 2) =>
    typeof value === "number" ? value.toFixed(digits) : "-";

  return (
    <section className="rounded-xl border border-slate-700 bg-panel p-4">
      <h2 className="mb-4 text-lg font-medium">Predictions History</h2>
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-slate-400">
              <th>ID</th>
              <th>Round</th>
              <th>Prediction</th>
              <th>Confidence</th>
              <th>Score</th>
              <th>Status</th>
              <th>PnL</th>
              <th>Paper</th>
              <th>Polymarket Entry</th>
              <th>Shares</th>
              <th>Paper PnL</th>
              <th>Reason</th>
            </tr>
          </thead>
          <tbody>
            {items.map((p) => (
              <tr key={p.id} className="border-t border-slate-800">
                <td>{p.id}</td>
                <td>{p.round_id}</td>
                <td>{p.prediction}</td>
                <td>{p.confidence.toFixed(2)}</td>
                <td>{p.score}</td>
                <td>{roundStatusByID.get(p.round_id) === "OPEN" ? "OPEN" : "RESOLVED"}</td>
                <td className={p.pnl >= 0 ? "text-good" : "text-bad"}>{p.pnl.toFixed(2)}</td>
                <td className="uppercase text-slate-300">{p.paper_fill_status || "-"}</td>
                <td>
                  {formatPolymarketOutcome(p.prediction, p.paper_effective_entry_price ?? p.paper_entry_price)}
                  {typeof p.paper_effective_entry_price === "number" && (
                    <div className="text-xs text-slate-500">
                      {formatCoefficient(p.paper_effective_entry_price)} · win {formatPaperWinProfit(p.paper_effective_entry_price, p.paper_cost ?? paperEntryAmount)}
                    </div>
                  )}
                </td>
                <td>{formatMaybeNumber(p.paper_shares, 2)}</td>
                <td
                  className={
                    typeof p.paper_pnl === "number"
                      ? p.paper_pnl >= 0
                        ? "text-good"
                        : "text-bad"
                      : "text-slate-400"
                  }
                >
                  {formatMaybeNumber(p.paper_pnl, 2)}
                </td>
                <td className="max-w-md truncate">{p.reason}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}
