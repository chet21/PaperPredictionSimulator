# btc-paper-simulator

BTCUSDT short-round direction **paper simulator** with Go + React.

Safety model:
- The default project mode is simulation-only.
- No wallet/private key integration is stored in this Go app.
- Optional guarded execution automation is disabled by default and uses a webhook boundary for any live order submission.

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
- `GET /api/trade-executions?limit=100`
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

Strategy Settings also includes `Shadow Live Trading Permissions`. These are separate per-shadow permissions for guarded execution. A checked shadow can create its own `trade_executions` record and, only when global live mode is `webhook`, submit an order request through the external executor. If global live trading is disabled, no shadow can execute. If global mode is `dry_run`, shadow permissions only create dry-run audit records.

Guarded execution automation can be enabled separately. The Go app does not store wallet private keys and does not sign Polymarket CLOB orders itself. Instead it decides when a trade passes risk checks, records every attempt in `trade_executions`, and can POST the normalized order request to a webhook service that uses an official Polymarket SDK.

`disabled` and `dry_run` can be switched from Strategy Settings without restarting the app. `webhook` can also be shown as `Production Webhook` in Strategy Settings, but only when it is explicitly unlocked by environment configuration.

Dry-run audit mode:
```bash
LIVE_TRADING_ENABLED=true
LIVE_TRADING_MODE=dry_run
LIVE_TRADING_MIN_CONFIDENCE=0.65
LIVE_TRADING_MAX_AMOUNT=1
LIVE_TRADING_MAX_PRICE=0.99
LIVE_TRADING_MIN_ROUND_SECONDS=30
```

Webhook mode:
```bash
LIVE_TRADING_ENABLED=true
LIVE_TRADING_MODE=webhook
LIVE_TRADING_EXECUTOR_URL=http://polymarket-executor:8787/orders
LIVE_TRADING_EXECUTOR_SECRET=change-this-long-random-secret
LIVE_TRADING_DASHBOARD_WEBHOOK_ENABLED=true
LIVE_TRADING_ORDER_TYPE=FOK
```

`LIVE_TRADING_DASHBOARD_WEBHOOK_ENABLED=true` only allows selecting `Production Webhook` in the dashboard. The app still requires `LIVE_TRADING_EXECUTOR_URL`, per-shadow permissions, and the usual risk checks before any order request is sent.

Real Polymarket order executor:
```bash
LIVE_TRADING_EXECUTOR_SECRET=change-this-long-random-secret
EXECUTOR_LIVE_ENABLED=true
EXECUTOR_MAX_AMOUNT_USDC=1
EXECUTOR_MAX_PRICE=0.99
EXECUTOR_MIN_ROUND_SECONDS=30
POLYMARKET_PRIVATE_KEY=0x...
POLYMARKET_FUNDER_ADDRESS=
POLYMARKET_SIGNATURE_TYPE=
POLYMARKET_CHAIN_ID=137
POLYMARKET_CLOB_HOST=https://clob.polymarket.com
POLYMARKET_RPC_URL=https://polygon-rpc.com
```

Run with the production-trading override:
```bash
docker compose -f docker-compose.yml -f docker-compose.prod-trading.yml up --build
```

The `polymarket-executor` service is the only service that receives `POLYMARKET_PRIVATE_KEY`. It checks `X-Executor-Secret`, requires `EXECUTOR_LIVE_ENABLED=true`, blocks orders over `EXECUTOR_MAX_AMOUNT_USDC`, blocks prices over `EXECUTOR_MAX_PRICE`, checks the current CLOB buy price before sending, and submits `BUY` market orders through `@polymarket/clob-client-v2` using `FOK` or `FAK`.

For direct EOA/API-key setups, leave `POLYMARKET_SIGNATURE_TYPE` and `POLYMARKET_FUNDER_ADDRESS` empty. For deposit-wallet or smart-wallet setups, set the signature type and funder address that match the wallet configuration supported by the current Polymarket SDK. If you already have CLOB API credentials, set `CLOB_API_KEY`, `CLOB_SECRET`, and `CLOB_PASS_PHRASE`; otherwise the executor derives credentials from the private key at startup.

Webhook request shape:
```json
{
  "prediction_id": 123,
  "round_id": 456,
  "market_slug": "btc-updown-5m-1780502400",
  "token_id": "1234567890",
  "prediction": "UP",
  "side": "BUY",
  "order_type": "FOK",
  "amount": 1,
  "max_price": 0.4762,
  "confidence": 0.67,
  "round_start": "2026-06-04T12:00:00Z",
  "round_end": "2026-06-04T12:05:00Z",
  "reason": "rule=..."
}
```

Expected webhook response:
```json
{
  "status": "submitted",
  "order_id": "0x...",
  "fill_price": 0.47,
  "filled_amount": 1
}
```

Recommended rollout: run `dry_run` first, verify `Trade Executions`, then connect a webhook in a locked-down environment with tiny limits and a separate kill switch/cancel-all flow.

For shadow analyzers, enable production permissions one strategy at a time in `Strategy Settings`:
- `Shadow Paper Entries` controls whether a shadow records paper Polymarket entries.
- `Shadow Live Trading Permissions` controls whether a shadow may pass through guarded execution.
- `Trade Executions` shows `source=shadow`, `strategy_name`, and `experiment_id` for shadow attempts.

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
- Trade Executions: dry-run/live execution audit and rejection reasons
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
