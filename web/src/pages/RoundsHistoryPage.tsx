import { useEffect, useState } from "react";
import api from "../api/client";
import type { Round } from "../types";

export default function RoundsHistoryPage() {
  const [items, setItems] = useState<Round[]>([]);

  useEffect(() => {
    api.getRounds(100).then((r) => setItems(r.data)).catch(console.error);
  }, []);

  return (
    <section className="rounded-xl border border-slate-700 bg-panel p-4">
      <h2 className="mb-4 text-lg font-medium">Rounds History</h2>
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-slate-400">
              <th>ID</th>
              <th>Start</th>
              <th>End</th>
              <th>Open</th>
              <th>Close</th>
              <th>Result</th>
            </tr>
          </thead>
          <tbody>
            {items.map((r) => (
              <tr key={r.id} className="border-t border-slate-800">
                <td>{r.id}</td>
                <td>{new Date(r.start_time).toLocaleString()}</td>
                <td>{new Date(r.end_time).toLocaleString()}</td>
                <td>{r.open_price.toFixed(2)}</td>
                <td>{r.close_price.toFixed(2)}</td>
                <td>{r.result || r.status}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}
