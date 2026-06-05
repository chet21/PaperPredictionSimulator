import type { AnalyticsDiagnostics, AnalyticsSummary, AutoLearnEvent, ExecutionMode, ExecutionSettings, MarketCurrent, MistakeReview, Prediction, Round, StrategyConfig, StrategyExperiment, TradeExecution } from "../types";

const api = {
  async getHealth() {
    return request<{ status: string }>("/api/health");
  },
  async getCurrentMarket() {
    return request<{ data: MarketCurrent | null }>("/api/market/current");
  },
  async getCurrentRound() {
    return request<{ data: Round | null }>("/api/rounds/current");
  },
  async getRounds(limit = 100) {
    return request<{ data: Round[] }>(`/api/rounds?limit=${limit}`);
  },
  async getPredictions(limit = 100) {
    return request<{ data: Prediction[] }>(`/api/predictions?limit=${limit}`);
  },
  async getTradeExecutions(limit = 100) {
    return request<{ data: TradeExecution[] }>(`/api/trade-executions?limit=${limit}`);
  },
  async getAnalyticsSummary() {
    return request<{ data: AnalyticsSummary }>("/api/analytics/summary");
  },
  async getAnalyticsDiagnostics() {
    return request<{ data: AnalyticsDiagnostics }>("/api/analytics/diagnostics");
  },
  async getStrategyExperiments(limit = 200, offset = 0, signalsOnly = false) {
    const signalsParam = signalsOnly ? "&signals_only=true" : "";
    return request<{ data: StrategyExperiment[] }>(`/api/analytics/experiments?limit=${limit}&offset=${offset}${signalsParam}`);
  },
  async getAutoLearnEvents(limit = 100) {
    return request<{ data: AutoLearnEvent[] }>(`/api/autolearn/events?limit=${limit}`);
  },
  async getReviews(limit = 100) {
    return request<{ data: MistakeReview[] }>(`/api/reviews?limit=${limit}`);
  },
  async getStrategyConfig() {
    return request<{ data: StrategyConfig }>("/api/strategy/config");
  },
  async updateStrategyConfig(config: Partial<StrategyConfig>) {
    return request<{ data: StrategyConfig }>("/api/strategy/config", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(config)
    });
  },
  async getExecutionSettings() {
    return request<{ data: ExecutionSettings }>("/api/execution/settings");
  },
  async updateExecutionSettings(mode: ExecutionMode) {
    return request<{ data: ExecutionSettings }>("/api/execution/settings", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ mode })
    });
  },
  async resetSimulator() {
    return request<{ status: string }>("/api/simulator/reset", {
      method: "POST"
    });
  }
};

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, init);
  if (!res.ok) {
    throw new Error(`${res.status} ${res.statusText}`);
  }
  return res.json() as Promise<T>;
}

export default api;
