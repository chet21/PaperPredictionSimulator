import { FormEvent, useEffect, useState } from "react";
import api from "../api/client";
import type { ExecutionMode, ExecutionSettings, StrategyConfig } from "../types";

type ShadowEntryKey = keyof Pick<StrategyConfig,
  | "shadow_entry_baseline"
  | "shadow_entry_asymmetric"
  | "shadow_entry_hard_vol_guard"
  | "shadow_entry_state_transition"
  | "shadow_entry_session_router"
  | "shadow_entry_precision_ensemble">;

type ShadowTradeKey = keyof Pick<StrategyConfig,
  | "shadow_trade_baseline"
  | "shadow_trade_asymmetric"
  | "shadow_trade_hard_vol_guard"
  | "shadow_trade_state_transition"
  | "shadow_trade_session_router"
  | "shadow_trade_precision_ensemble">;

const shadowEntryOptions: Array<{ entryKey: ShadowEntryKey; tradeKey: ShadowTradeKey; label: string; description: string }> = [
  { entryKey: "shadow_entry_baseline", tradeKey: "shadow_trade_baseline", label: "baseline_abs2", description: "Classic absolute momentum threshold." },
  { entryKey: "shadow_entry_asymmetric", tradeKey: "shadow_trade_asymmetric", label: "asym_up2_down1", description: "Asymmetric UP/DOWN trigger." },
  { entryKey: "shadow_entry_hard_vol_guard", tradeKey: "shadow_trade_hard_vol_guard", label: "hard_vol_guard_up2_down1", description: "Momentum with hard volatility skip." },
  { entryKey: "shadow_entry_state_transition", tradeKey: "shadow_trade_state_transition", label: "state_transition_trap_v1", description: "State transition / Markov-style analyzer." },
  { entryKey: "shadow_entry_session_router", tradeKey: "shadow_trade_session_router", label: "session_router_v1", description: "Routes by time/session and market texture." },
  { entryKey: "shadow_entry_precision_ensemble", tradeKey: "shadow_trade_precision_ensemble", label: "precision_ensemble_v1", description: "Conservative ensemble built from recent failure/confirmation patterns." }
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
  const [executionMode, setExecutionMode] = useState<ExecutionMode>("disabled");
  const [executionSettings, setExecutionSettings] = useState<ExecutionSettings | null>(null);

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
    api.getExecutionSettings().then((res) => {
      setExecutionMode(res.data.mode);
      setExecutionSettings(res.data);
    }).catch(console.error);
  }, []);

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    const [res, executionRes] = await Promise.all([
      api.updateStrategyConfig({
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
      shadow_entry_session_router: config?.shadow_entry_session_router ?? false,
      shadow_entry_precision_ensemble: config?.shadow_entry_precision_ensemble ?? false,
      shadow_trade_baseline: config?.shadow_trade_baseline ?? false,
      shadow_trade_asymmetric: config?.shadow_trade_asymmetric ?? false,
      shadow_trade_hard_vol_guard: config?.shadow_trade_hard_vol_guard ?? false,
      shadow_trade_state_transition: config?.shadow_trade_state_transition ?? false,
      shadow_trade_session_router: config?.shadow_trade_session_router ?? false,
      shadow_trade_precision_ensemble: config?.shadow_trade_precision_ensemble ?? false
      }),
      api.updateExecutionSettings(executionMode)
    ]);
    setConfig(res.data);
    setExecutionMode(executionRes.data.mode);
    setExecutionSettings(executionRes.data);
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
        <div className="rounded-lg border border-slate-700 bg-slate-950/40 p-3">
          <div className="mb-2 font-medium text-slate-200">Execution Mode</div>
          <div className="grid gap-2 md:grid-cols-3">
            <label className="flex gap-3 rounded-md border border-slate-800 bg-slate-900/60 p-3">
              <input
                className="mt-1 h-4 w-4 accent-cyan-300"
                type="radio"
                name="execution_mode"
                checked={executionMode === "disabled"}
                onChange={() => setExecutionMode("disabled")}
              />
              <span>
                <span className="block text-sm font-medium text-slate-200">Disabled</span>
                <span className="block text-xs text-slate-500">Do not create execution records or send order requests.</span>
              </span>
            </label>
            <label className="flex gap-3 rounded-md border border-slate-800 bg-slate-900/60 p-3">
              <input
                className="mt-1 h-4 w-4 accent-cyan-300"
                type="radio"
                name="execution_mode"
                checked={executionMode === "dry_run"}
                onChange={() => setExecutionMode("dry_run")}
              />
              <span>
                <span className="block text-sm font-medium text-slate-200">Dry Run</span>
                <span className="block text-xs text-slate-500">Record guarded execution attempts without placing real orders.</span>
              </span>
            </label>
            <label className={`flex gap-3 rounded-md border p-3 ${executionSettings?.production_webhook_available ? "border-amber-700/40 bg-amber-950/20" : "border-slate-800 bg-slate-900/40 opacity-70"}`}>
              <input
                className="mt-1 h-4 w-4 accent-amber-300"
                type="radio"
                name="execution_mode"
                disabled={!executionSettings?.production_webhook_available}
                checked={executionMode === "webhook"}
                onChange={() => setExecutionMode("webhook")}
              />
              <span>
                <span className="block text-sm font-medium text-amber-100">Production Webhook</span>
                <span className="block text-xs text-slate-500">
                  Submit guarded order requests to the configured executor.
                  {!executionSettings?.production_webhook_available && executionSettings?.production_webhook_reason && (
                    <span className="mt-1 block text-amber-300">{executionSettings.production_webhook_reason}</span>
                  )}
                </span>
              </span>
            </label>
          </div>
        </div>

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
                <label key={option.entryKey} className="flex gap-3 rounded-md border border-slate-800 bg-slate-900/60 p-3">
                  <input
                    className="mt-1 h-4 w-4 accent-cyan-300"
                    type="checkbox"
                    checked={Boolean(config[option.entryKey])}
                    onChange={(e) => setConfig({ ...config, [option.entryKey]: e.target.checked })}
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

        {config && (
          <div className="rounded-lg border border-amber-500/40 bg-amber-950/20 p-3">
            <div className="mb-1 font-medium text-amber-100">Shadow Live Trading Permissions</div>
            <p className="mb-3 text-sm text-amber-200/80">
              Checked shadows may create guarded execution records and, when global live mode is webhook, submit orders through the configured executor.
            </p>
            <div className="grid gap-2 md:grid-cols-2">
              {shadowEntryOptions.map((option) => (
                <label key={option.tradeKey} className="flex gap-3 rounded-md border border-amber-700/40 bg-slate-900/60 p-3">
                  <input
                    className="mt-1 h-4 w-4 accent-amber-300"
                    type="checkbox"
                    checked={Boolean(config[option.tradeKey])}
                    onChange={(e) => setConfig({ ...config, [option.tradeKey]: e.target.checked })}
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
