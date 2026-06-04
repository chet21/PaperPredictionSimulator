import { FormEvent, useEffect, useState } from "react";
import api from "../api/client";
import type { StrategyConfig } from "../types";

type ShadowEntryKey = keyof Pick<StrategyConfig,
  | "shadow_entry_baseline"
  | "shadow_entry_asymmetric"
  | "shadow_entry_hard_vol_guard"
  | "shadow_entry_state_transition"
  | "shadow_entry_session_router">;

const shadowEntryOptions: Array<{ key: ShadowEntryKey; label: string; description: string }> = [
  { key: "shadow_entry_baseline", label: "baseline_abs2", description: "Classic absolute momentum threshold." },
  { key: "shadow_entry_asymmetric", label: "asym_up2_down1", description: "Asymmetric UP/DOWN trigger." },
  { key: "shadow_entry_hard_vol_guard", label: "hard_vol_guard_up2_down1", description: "Momentum with hard volatility skip." },
  { key: "shadow_entry_state_transition", label: "state_transition_trap_v1", description: "State transition / Markov-style analyzer." },
  { key: "shadow_entry_session_router", label: "session_router_v1", description: "Routes by time/session and market texture." }
];

export default function StrategySettingsPage() {
  const [minConfidence, setMinConfidence] = useState(0.4);
  const [virtualAmount, setVirtualAmount] = useState(10);
  const [paperEntryAmount, setPaperEntryAmount] = useState(1);
  const [paperWaitForTargetCoefficient, setPaperWaitForTargetCoefficient] = useState(false);
  const [paperTargetCoefficient, setPaperTargetCoefficient] = useState(2.1);
  const [paperTrailAfterTarget, setPaperTrailAfterTarget] = useState(false);
  const [paperTrailingReversalPct, setPaperTrailingReversalPct] = useState(3);
  const [status, setStatus] = useState("");
  const [resetStatus, setResetStatus] = useState("");
  const [config, setConfig] = useState<StrategyConfig | null>(null);

  useEffect(() => {
    api.getStrategyConfig().then((res) => {
      setMinConfidence(res.data.min_confidence);
      setVirtualAmount(res.data.virtual_amount);
      setPaperEntryAmount(res.data.paper_entry_amount);
      setPaperWaitForTargetCoefficient(res.data.paper_wait_for_target_coefficient);
      setPaperTargetCoefficient(res.data.paper_target_coefficient);
      setPaperTrailAfterTarget(res.data.paper_trail_after_target);
      setPaperTrailingReversalPct(res.data.paper_trailing_reversal_pct);
      setConfig(res.data);
    }).catch(console.error);
  }, []);

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    const res = await api.updateStrategyConfig({
      min_confidence: minConfidence,
      virtual_amount: virtualAmount,
      paper_entry_amount: paperEntryAmount,
      paper_wait_for_target_coefficient: paperWaitForTargetCoefficient,
      paper_target_coefficient: paperTargetCoefficient,
      paper_trail_after_target: paperTrailAfterTarget,
      paper_trailing_reversal_pct: paperTrailingReversalPct,
      shadow_entry_baseline: config?.shadow_entry_baseline ?? false,
      shadow_entry_asymmetric: config?.shadow_entry_asymmetric ?? false,
      shadow_entry_hard_vol_guard: config?.shadow_entry_hard_vol_guard ?? false,
      shadow_entry_state_transition: config?.shadow_entry_state_transition ?? false,
      shadow_entry_session_router: config?.shadow_entry_session_router ?? false
    });
    setConfig(res.data);
    setStatus("Saved");
  };

  const onReset = async () => {
    const confirmed = window.confirm("Reset all simulation stats and history? This action cannot be undone.");
    if (!confirmed) {
      return;
    }
    await api.resetSimulator();
    setResetStatus("Simulation data reset. New cycle will start from fresh ticks.");
  };

  return (
    <section className="rounded-xl border border-slate-700 bg-panel p-4">
      <h2 className="mb-4 text-lg font-medium">Strategy Settings</h2>
      <form className="space-y-4" onSubmit={onSubmit}>
        <label className="block">
          <span className="mb-1 block text-sm text-slate-300">MIN_CONFIDENCE (0-1)</span>
          <input
            className="w-full rounded-md border border-slate-600 bg-slate-900 px-3 py-2"
            type="number"
            step="0.01"
            min={0}
            max={1}
            value={minConfidence}
            onChange={(e) => setMinConfidence(Number(e.target.value))}
          />
        </label>

        <label className="block">
          <span className="mb-1 block text-sm text-slate-300">Virtual Amount</span>
          <input
            className="w-full rounded-md border border-slate-600 bg-slate-900 px-3 py-2"
            type="number"
            step="1"
            min={1}
            value={virtualAmount}
            onChange={(e) => setVirtualAmount(Number(e.target.value))}
          />
        </label>

        <label className="block">
          <span className="mb-1 block text-sm text-slate-300">Paper Entry Amount ($)</span>
          <input
            className="w-full rounded-md border border-slate-600 bg-slate-900 px-3 py-2"
            type="number"
            step="0.01"
            min={1}
            value={paperEntryAmount}
            onChange={(e) => setPaperEntryAmount(Number(e.target.value))}
          />
          <span className="mt-1 block text-xs text-slate-500">
            Used for paper Polymarket entries. Profit is calculated from entry odds: shares = amount / odds.
          </span>
        </label>

        <div className="rounded-lg border border-slate-700 bg-slate-950/40 p-3">
          <label className="flex items-start gap-3">
            <input
              className="mt-1 h-4 w-4 accent-cyan-300"
              type="checkbox"
              checked={paperWaitForTargetCoefficient}
              onChange={(e) => setPaperWaitForTargetCoefficient(e.target.checked)}
            />
            <span>
              <span className="block text-sm font-medium text-slate-200">Wait For Target Coefficient</span>
              <span className="block text-xs text-slate-500">
                Pick a direction first, then only paper-fill when Polymarket odds reach the coefficient you want.
              </span>
            </span>
          </label>
          {paperWaitForTargetCoefficient && (
            <div className="mt-3 space-y-3">
              <label className="block">
                <span className="mb-1 block text-sm text-slate-300">Target Coefficient</span>
                <input
                  className="w-full rounded-md border border-slate-600 bg-slate-900 px-3 py-2"
                  type="number"
                  step="0.01"
                  min={1.01}
                  value={paperTargetCoefficient}
                  onChange={(e) => setPaperTargetCoefficient(Number(e.target.value))}
                />
                <span className="mt-1 block text-xs text-slate-500">
                  Example: 2.10 means max share price around {(1 / Math.max(paperTargetCoefficient, 1.01)).toFixed(3)}.
                </span>
              </label>

              <label className="flex items-start gap-3 rounded-md border border-slate-800 bg-slate-900/60 p-3">
                <input
                  className="mt-1 h-4 w-4 accent-cyan-300"
                  type="checkbox"
                  checked={paperTrailAfterTarget}
                  onChange={(e) => setPaperTrailAfterTarget(e.target.checked)}
                />
                <span>
                  <span className="block text-sm font-medium text-slate-200">Trail After Target</span>
                  <span className="block text-xs text-slate-500">
                    After the target coefficient is touched, keep waiting while it improves and paper-fill on the first configured pullback.
                  </span>
                </span>
              </label>

              {paperTrailAfterTarget && (
                <label className="block">
                  <span className="mb-1 block text-sm text-slate-300">Trailing Reversal %</span>
                  <input
                    className="w-full rounded-md border border-slate-600 bg-slate-900 px-3 py-2"
                    type="number"
                    step="0.1"
                    min={0.1}
                    max={50}
                    value={paperTrailingReversalPct}
                    onChange={(e) => setPaperTrailingReversalPct(Number(e.target.value))}
                  />
                  <span className="mt-1 block text-xs text-slate-500">
                    If best coefficient is x2.50 and reversal is {paperTrailingReversalPct.toFixed(1)}%, paper entry triggers near x
                    {(2.5 * (1 - paperTrailingReversalPct / 100)).toFixed(2)}.
                  </span>
                </label>
              )}
            </div>
          )}
        </div>

        {config && (
          <div className="rounded-lg border border-slate-700 bg-slate-950/40 p-3">
            <div className="mb-1 font-medium text-slate-200">Shadow Paper Entries</div>
            <p className="mb-3 text-sm text-slate-400">
              Checked shadows will create their own paper-only Polymarket entry on every new round. No real orders are placed.
            </p>
            <div className="grid gap-2 md:grid-cols-2">
              {shadowEntryOptions.map((option) => (
                <label key={option.key} className="flex gap-3 rounded-md border border-slate-800 bg-slate-900/60 p-3">
                  <input
                    className="mt-1 h-4 w-4 accent-cyan-300"
                    type="checkbox"
                    checked={Boolean(config[option.key])}
                    onChange={(e) => setConfig({ ...config, [option.key]: e.target.checked })}
                  />
                  <span>
                    <span className="block text-sm font-medium text-slate-200">{option.label}</span>
                    <span className="block text-xs text-slate-500">{option.description}</span>
                  </span>
                </label>
              ))}
            </div>
          </div>
        )}

        <button className="rounded-md bg-accent px-4 py-2 font-medium text-slate-900" type="submit">
          Save
        </button>
        {status && <p className="text-sm text-good">{status}</p>}
      </form>

      {config && (
        <div className="mt-6 rounded-lg border border-slate-700 bg-slate-900/40 p-3 text-sm">
          <div className="mb-1 font-medium text-slate-200">Adaptive State (paper-only)</div>
          <div className="text-slate-300">Active thresholds: UP {config.active_up_threshold}, DOWN {config.active_down_threshold}</div>
          <div className="text-slate-300">
            Shadow weights: baseline {config.shadow_weight_baseline.toFixed(2)} | asym {config.shadow_weight_asymmetric.toFixed(2)} | hard-vol{" "}
            {config.shadow_weight_hard_vol_guard.toFixed(2)} | state {config.shadow_weight_state_transition.toFixed(2)}
          </div>
        </div>
      )}

      <div className="mt-6 border-t border-slate-700 pt-4">
        <h3 className="text-sm font-medium text-slate-200">Danger Zone</h3>
        <p className="mt-1 text-sm text-slate-400">Reset all rounds, predictions, reviews, analytics history, and virtual balance progression.</p>
        <button className="mt-3 rounded-md bg-red-600 px-4 py-2 font-medium text-white hover:bg-red-500" type="button" onClick={onReset}>
          Reset All Statistics
        </button>
        {resetStatus && <p className="mt-2 text-sm text-amber-300">{resetStatus}</p>}
      </div>
    </section>
  );
}
