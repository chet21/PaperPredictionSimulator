import { useCallback, useEffect, useMemo, useState } from "react";
import { Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import api from "../api/client";
import { useWs } from "../hooks/useWs";
import type { AnalyticsSummary, MarketCurrent, Prediction, PriceTick, Round } from "../types";
import StatCard from "../components/StatCard";
import { formatPaperWinProfit, formatPolymarketOutcome } from "../utils/polymarketFormat";

export default function OverviewPage() {
  const [market, setMarket] = useState<MarketCurrent | null>(null);
  const [currentRound, setCurrentRound] = useState<Round | null>(null);
  const [rounds, setRounds] = useState<Round[]>([]);
  const [predictions, setPredictions] = useState<Prediction[]>([]);
  const [analytics, setAnalytics] = useState<AnalyticsSummary | null>(null);
  const [nowMs, setNowMs] = useState<number>(Date.now());

  const load = useCallback(async () => {
    const [m, r, allRounds, allPreds, summary] = await Promise.all([
      api.getCurrentMarket(),
      api.getCurrentRound(),
      api.getRounds(50),
      api.getPredictions(50),
      api.getAnalyticsSummary()
    ]);
    setMarket(m.data);
    setCurrentRound(r.data);
    setRounds(allRounds.data);
    setPredictions(allPreds.data);
    setAnalytics(summary.data);
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    const timer = window.setInterval(() => {
      setNowMs(Date.now());
    }, 1000);
    return () => window.clearInterval(timer);
  }, []);

  useEffect(() => {
    const refreshMarket = window.setInterval(() => {
      void api
        .getCurrentMarket()
        .then((res) => setMarket(res.data))
        .catch(() => undefined);
    }, 10000);
    return () => window.clearInterval(refreshMarket);
  }, []);

  useWs(
    useCallback(
      (evt) => {
        if (evt.event === "price_tick") {
          const payload = evt.payload as PriceTick;
          setMarket((prev) => ({
            ...(prev ?? {}),
            tick: payload
          }));
        }
        if (evt.event === "round_started" || evt.event === "round_closed" || evt.event === "prediction_created" || evt.event === "analytics_updated") {
          void load();
        }
      },
      [load]
    )
  );

  const priceSeries = useMemo(
    () =>
      rounds
        .slice()
        .reverse()
        .map((r) => ({ time: new Date(r.end_time).toLocaleTimeString(), close: Number(r.close_price.toFixed(2)) })),
    [rounds]
  );

  const pnlSeries = useMemo(
    () =>
      predictions
        .slice()
        .reverse()
        .map((p, idx) => ({ idx: idx + 1, pnl: p.pnl })),
    [predictions]
  );

  const roundEndsIn = useMemo(() => {
    if (!currentRound) {
      return "-";
    }
    const endMs = new Date(currentRound.end_time).getTime();
    const diffSeconds = Math.max(0, Math.floor((endMs - nowMs) / 1000));
    const minutes = Math.floor(diffSeconds / 60)
      .toString()
      .padStart(2, "0");
    const seconds = (diffSeconds % 60).toString().padStart(2, "0");
    return `${minutes}:${seconds}`;
  }, [currentRound, nowMs]);

  const referenceLabel = useMemo(() => {
    const ref = market?.reference;
    if (!ref) {
      return "-";
    }
    if (ref.reference_price_type === "final_price") {
      return "Final (closed)";
    }
    if (ref.reference_price_type === "price_to_beat") {
      return "Price To Beat";
    }
    if (ref.reference_price_type === "historical_final_price") {
      return "Historical Final";
    }
    if (ref.reference_price_type === "historical_price_to_beat") {
      return "Historical PTB";
    }
    return "Unavailable";
  }, [market]);

  const computedDelta = useMemo(() => {
    if (!market?.tick || !market.reference?.reference_price) {
      return undefined;
    }
    return market.tick.price - market.reference.reference_price;
  }, [market]);

  const computedDeltaPct = useMemo(() => {
    if (computedDelta === undefined || !market?.reference?.reference_price) {
      return undefined;
    }
    return (computedDelta / market.reference.reference_price) * 100;
  }, [computedDelta, market]);

  return (
    <div className="space-y-4">
      <div className="grid gap-4 md:grid-cols-5">
        <StatCard label="Spot BTCUSDT (Binance)" value={market?.tick ? `$${market.tick.price.toFixed(2)}` : "-"} />
        <StatCard
          label="Reference BTC (Polymarket/Chainlink)"
          value={market?.reference?.reference_price ? `$${market.reference.reference_price.toFixed(2)}` : "-"}
        />
        <StatCard label="Delta Spot-Ref" value={computedDelta !== undefined ? computedDelta.toFixed(2) : "-"} />
        <StatCard label="Delta %" value={computedDeltaPct !== undefined ? `${computedDeltaPct.toFixed(3)}%` : "-"} />
        <StatCard
          label="Polymarket UP"
          value={formatPolymarketOutcome("Up", market?.reference?.up_price)}
          subValue={`best ask · win ${formatPaperWinProfit(market?.reference?.up_price, 1)} / $1`}
        />
        <StatCard
          label="Polymarket DOWN"
          value={formatPolymarketOutcome("Down", market?.reference?.down_price)}
          subValue={`best ask · win ${formatPaperWinProfit(market?.reference?.down_price, 1)} / $1`}
        />
        <StatCard label="Reference Type" value={referenceLabel} />
        <StatCard label="Feed Source" value={market?.tick?.source ?? "-"} />
        <StatCard label="Current Round" value={currentRound ? `#${currentRound.id}` : "-"} />
        <StatCard label="Round Ends In" value={roundEndsIn} />
        <StatCard label="Win Rate" value={analytics ? `${(analytics.win_rate * 100).toFixed(1)}%` : "-"} />
        <StatCard label="Virtual Balance" value={analytics ? analytics.virtual_balance.toFixed(2) : "-"} />
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        <section className="rounded-xl border border-slate-700 bg-panel p-4">
          <h2 className="mb-3 text-lg font-medium">Round Close Prices</h2>
          <div className="h-64">
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={priceSeries}>
                <XAxis dataKey="time" hide />
                <YAxis domain={["auto", "auto"]} />
                <Tooltip />
                <Line type="monotone" dataKey="close" stroke="#06b6d4" dot={false} />
              </LineChart>
            </ResponsiveContainer>
          </div>
        </section>

        <section className="rounded-xl border border-slate-700 bg-panel p-4">
          <h2 className="mb-3 text-lg font-medium">Recent Prediction PnL</h2>
          <div className="h-64">
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={pnlSeries}>
                <XAxis dataKey="idx" />
                <YAxis />
                <Tooltip />
                <Line type="monotone" dataKey="pnl" stroke="#22c55e" dot={false} />
              </LineChart>
            </ResponsiveContainer>
          </div>
        </section>
      </div>
    </div>
  );
}
