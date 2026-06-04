import { useEffect, useState } from "react";
import api from "../api/client";
import type { MistakeReview } from "../types";

export default function MistakeReviewsPage() {
  const [items, setItems] = useState<MistakeReview[]>([]);

  useEffect(() => {
    api.getReviews(100).then((r) => setItems(r.data)).catch(console.error);
  }, []);

  return (
    <section className="rounded-xl border border-slate-700 bg-panel p-4">
      <h2 className="mb-4 text-lg font-medium">Mistake Reviews</h2>
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-slate-400">
              <th>ID</th>
              <th>Prediction ID</th>
              <th>Round ID</th>
              <th>Category</th>
              <th>Notes</th>
            </tr>
          </thead>
          <tbody>
            {items.map((m) => (
              <tr key={m.id} className="border-t border-slate-800">
                <td>{m.id}</td>
                <td>{m.prediction_id}</td>
                <td>{m.round_id}</td>
                <td>{m.category}</td>
                <td>{m.notes}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}
