# btc-paper-simulator

BTCUSDT short-round direction **paper simulator** with Go + React.

Safety guarantee:
- This project is simulation-only.
- No real trading, no wallet/private key integration, no order execution, no betting or real-money positions.

## Stack
- Backend: Go, Gin, SQLite, WebSocket
- Frontend: React + TypeScript + Vite + TailwindCSS + Recharts

## Features
- Collects BTCUSDT ticks (`simulated` by default, optional public Binance price feed)
- Can align 5-minute virtual rounds to real Polymarket `BTC Up or Down 5m` windows (`btc-updown-5m-<epoch>`)
- Builds virtual 5-minute rounds with open/close and UP/DOWN/DRAW result
- Runs Strategy V1 before each round (momentum 1m/3m/5m + 5m volatility + score)
- Active Strategy V1 rule uses configurable dynamic thresholds (`active_up_threshold`, `active_down_threshold`) with hard volatility guard (`SKIP` if `volatility_5m > 0.00015`)
- Confidence is capped to reduce overconfidence tails (`max 0.8`)
- Stores predictions with confidence, features JSON, reason
- Logs shadow strategy experiments (`baseline_abs2`, `asym_up2_down1`, `hard_vol_guard_up2_down1`, `state_transition_trap_v1`) for online A/B/C/D comparison
- Optional auto-learning loop (paper-only): adjusts `MIN_CONFIDENCE`, active thresholds, and shadow analyzer weights from recent win/loss behavior
- Resolves virtual PnL on close (+amount / -amount / 0 for SKIP)
- Analytics: win rate, virtual balance, drawdown, streaks, directional accuracy, confidence buckets
- Mistake reviews:
  - `false_momentum`
  - `high_volatility_noise`
  - `late_reversal`
  - `sideways_market`
  - `overconfidence`
- Live dashboard updates over WebSocket events:
  - `price_tick`
  - `round_started`
  - `round_closed`
  - `prediction_created`
  - `analytics_updated`
  - `autolearn_updated`

## Project structure

```text
cmd/api
internal/
  api
  analytics
  config
  marketdata
  rounds
  simulator
  storage
  strategy
web/
```

## API
- `GET /api/health`
- `GET /api/market/current` (spot tick + optional Polymarket/Chainlink reference snapshot + delta)
- `GET /api/rounds/current`
- `GET /api/rounds?limit=100`
- `GET /api/predictions?limit=100`
- `GET /api/analytics/summary`
- `GET /api/analytics/diagnostics`
- `GET /api/analytics/experiments?limit=200`
- `GET /api/autolearn/events?limit=100`
- `GET /api/reviews?limit=100`
- `GET /api/strategy/config`
- `PUT /api/strategy/config`
- `POST /api/simulator/reset`
- WebSocket: `/ws`

## Local setup

### 1) Backend
```bash
cp .env.example .env
go mod tidy
go run ./cmd/api
```

Recommended real-feed setup (paper-only):
```bash
MARKET_SOURCE=polymarket
```
This mode keeps using public BTCUSDT ticks from Binance, but round start/end boundaries are synced to Polymarket BTC Up/Down 5m rounds.

Paper Polymarket execution emulation is also available and remains simulation-only:
```bash
PAPER_POLYMARKET_ENABLED=true
PAPER_POLYMARKET_SLIPPAGE_BPS=1
PAPER_POLYMARKET_FEE_BPS=0
```
When a prediction is created, the app records the public UP/DOWN odds snapshot, estimated paper fill price, virtual shares, cost, payout, and paper PnL. It does not connect wallets, sign orders, or place real-money positions.

`Paper Entry Amount` in Strategy Settings controls the paper stake used for Polymarket-style entries and defaults to `$1`. Paper PnL uses the entry odds from that round: `shares = paper_entry_amount / entry_odds`, then winning payout is `shares` and net PnL is `payout - paper_entry_amount`.

`Wait For Target Coefficient` can be enabled for paper entries. For example, target coefficient `2.10` means the simulator waits for an effective share price of about `1 / 2.10 = 0.476` or better before marking a paper entry as filled. If the coefficient is not reached during the round, the paper entry remains `waiting_target` and no shares are purchased.

Strategy Settings includes `Shadow Paper Entries` checkboxes. Enabled shadows continue to run as analyzers, but also create their own paper-only Polymarket entry per round, with separate odds, virtual shares, and paper PnL shown in Analyzers Lab.

### 2) Frontend
```bash
cd web
npm install
npm run dev
```

Open:
- Frontend: [http://localhost:5173](http://localhost:5173)
- API: [http://localhost:8080/api/health](http://localhost:8080/api/health)

## Docker

```bash
cp .env.example .env
docker compose up --build
```

Open:
- Dashboard: [http://localhost:3000](http://localhost:3000)
- API: [http://localhost:8080/api/health](http://localhost:8080/api/health)

## Docker Dev (hot reload, no rebuild on code changes)

Uses:
- `air` for Go backend auto-restart
- Vite dev server for React HMR

Run:
```bash
cp .env.example .env
docker compose -f docker-compose.dev.yml up
```

Open:
- Frontend: [http://localhost:5173](http://localhost:5173)
- API: [http://localhost:8080/api/health](http://localhost:8080/api/health)

## Dashboard pages
- Overview: current price, active round, quick KPIs, price/PnL charts
- Rounds History: open/close and result by round
- Predictions History: prediction, confidence, score, PnL, reason
- Analyzers Lab: per-round signals and factual results across all shadow analyzers
- Analytics: summary KPIs + confidence bucket chart
- Mistake Reviews: categorized failed predictions with notes
- Strategy Settings: live update for `MIN_CONFIDENCE` and virtual amount
- Self-Learning Log: change history with `better/worse/neutral/pending` outcomes

## Price notes
- `Spot BTCUSDT` comes from Binance public ticker.
- `Reference BTC (Polymarket/Chainlink)` comes from Polymarket `BTC Up or Down 5m` event metadata (`priceToBeat` / `finalPrice`) when present.
- If Polymarket does not expose reference metadata for the active round yet, the reference field is shown as unavailable.

## Tests
Unit tests cover:
- round result calculation
- momentum calculation
- volatility calculation
- strategy decision
- confidence calculation
- virtual PnL calculation
- analytics calculations
- mistake classification
- Polymarket round resolver and round alignment fallback logic

Run:
```bash
go test ./...
```
