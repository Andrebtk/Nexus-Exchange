# Nexus — a limit order book matching engine in Go

[![CI](https://github.com/Andrebtk/Nexus---a-high-performance-matching-engine-in-GO/actions/workflows/ci.yml/badge.svg)](https://github.com/Andrebtk/Nexus---a-high-performance-matching-engine-in-GO/actions/workflows/ci.yml)

Nexus is a full-stack stock exchange simulator. A Go matching engine fills limit orders by price-time priority, PostgreSQL keeps accounts and orders, market-maker bots provide liquidity around live prices, and a React trading terminal lets you trade with $1,000 of simulated cash.

**Live demo:** https://nexus-trading-app.vercel.app

> The backend runs on a free hosting plan and sleeps when idle. On a first visit it can take up to a minute to wake up; the chart and order book fill in on their own once it responds.

## Features

### Matching engine
- **Limit order book** with strict price-time (FIFO) priority, one book per symbol.
- **Per-symbol locking**: each book has its own lock, so orders on different symbols are matched in parallel.
- **Partial fills, cancellation and refunds**: buy orders reserve cash up front; better-priced fills and cancellations refund the difference.
- **Integer-cent money**: every price and amount is an `int64` number of cents, in Go, in PostgreSQL (`BIGINT`) and in the API. Floating point never touches a balance.
- **Atomic, idempotent settlement**: each fill (trade record, both orders, both positions, realized P&L and cash) is written in one database transaction. Each fill carries a key unique to the server process that matched it, so a retry can never apply it twice, and two copies of the server running side by side during a deploy never mistake each other's fills for repeats.
- **Double-entry ledger**: every cash movement is a journal whose entries sum to zero, enforced by a database trigger. Balances are reconciled against the ledger on startup and hourly.
- **Self-trade prevention**: an order that would match the same user's resting order is rejected.
- **Average-cost P&L**: cost basis per user and symbol, with realized profit and loss on every sell.
- **Market-maker bots** (`internal/marketmaker`) keep a fair price that moves in small random cent steps and is pulled towards the live [Twelve Data](https://twelvedata.com) price (or a fixed fallback without an API key). Each bot keeps six quotes a side around it, cancels quotes that go stale, and now and then crosses the spread with an immediate-or-cancel order, which is what makes trades.
- **Trade tape and candles**: every fill is recorded as a trade (price, size, aggressor side, time), saved to PostgreSQL and aggregated into OHLCV candles at 5s, 15s, 1m, 5m and 15m.
- **Leaderboard**: users ranked by total P&L, with open positions valued at the best bid.
- **Restart safe**: the in-memory books are rebuilt from open orders, and the last 24 hours of trades are reloaded, on startup.

### Trading UI
- Trading terminal with symbol tabs, last price / bid / ask / spread, a candlestick chart with volume (drawn in SVG, with a crosshair and OHLC readout), an order book with depth bars, and a limit order form.
- Recent trades tape with **All** and **Users** tabs, to see every trade or only those involving a real user rather than two bots.
- Open orders (with one-click cancel), account summary and positions on the same screen; a portfolio page with full order history and a public leaderboard.
- Market-data connection indicator and a first-visit notice about the free-tier cold start.
- Responsive layout that fills the window on desktop and stacks on tablet and phone.

### Security
- JWT authentication (HS256 only) and bcrypt password hashing.
- Every order endpoint takes the user from the token, never from the request body.
- Failed-login limiting per email, a CORS allow-list, and no secrets in the repository.

## Performance

Benchmarks run the engine with no database behind it, on an order flow where about half the volume trades and the book stays a steady size. Results on an Apple M1 (8 cores), median of 6 runs:

| Benchmark | ns / order | Orders / second |
|---|---|---|
| Order book only, 1 goroutine | 260 | ~3.8M |
| Order book only, 8 goroutines, 4 symbols | 269 | ~3.7M |
| Order book only, 8 goroutines, 1 symbol | 332 | ~3.0M |
| Full `RouteOrder` path, 1 goroutine | 453 | ~2.2M |
| Full `RouteOrder` path, 8 goroutines, 4 symbols | 519 | ~1.9M |

Every case uses 3 allocations (~200 bytes) per order. The full path also records each trade on the tape and hands each fill to the settlement goroutine. Results vary by roughly ±20% with machine load. Run them with:

```bash
go test -run '^$' -bench . -benchmem ./internal/engine/
```

## Architecture

```text
React UI ──REST──▶ Gin API ──▶ Exchange.RouteOrder ──▶ OrderBook (one per symbol)
                     │    ▲                                 │ fills
                     │    └──── trades, candles ◀── trade tape (one per symbol)
                     ▼                                      ▼
                 PostgreSQL ◀──────────────────── settlement worker
```

- **Exchange** (`internal/engine/exchange.go`) routes each order to its symbol's book. Fills are queued, in order, to a single settlement worker, which applies each one in a single database transaction (`internal/services/settlement.go`).
- **OrderBook** keeps sorted `bidPrices` / `askPrices` slices that point to per-price **Limit** levels. Each level holds a doubly linked FIFO queue of orders.
- **Trade tape** (`internal/engine/trades.go`) records each fill while the book lock is held, so trades are in exact match order. It has its own lock, so reading trades or building candles never blocks matching. Trades are saved by the settlement worker, kept for 2 days, and the last 24 hours are reloaded on startup.
- **Orders** are stored with their original quantity and a `filled_quantity`, so partial fills survive restarts.
- **Oracle** (`internal/oracle`) caches Twelve Data prices that the bots quote around.

### Money and the ledger

All money is integer cents. Every movement of cash is a **journal** in `ledger_journals`, with entries in `ledger_entries` that must sum to zero; a deferred constraint trigger rejects any transaction that leaves a journal unbalanced. The accounts are each user's `cash` and `reserved` (held for open buy orders), the market-maker `bot`, and `funding`, where starting balances come from.

| Event | Entries |
|---|---|
| Sign-up | funding −$1,000 · user cash +$1,000 |
| Place a buy (q × limit p) | cash −q·p · reserved +q·p |
| Buy fills at price x ≤ p | reserved −q·p · cash +q·(p−x) · seller (user cash or bot) +q·x |
| Sell fills at price x | seller cash +q·x · buyer side as above |
| Cancel a buy with r unfilled | reserved −r·p · cash +r·p |

`users.balance_cents` is a cached total that only `postJournal` (`internal/services/ledger.go`) changes, in the same transaction as the journal. `LedgerService.Reconcile` checks that every journal balances, that each balance equals the user's ledger cash, and that their reserved cash equals what their open buy orders hold.

Placing an order, cancelling one, settling a fill and signing up are each one transaction. If the server stops with fills matched in memory but not yet settled, none of those fills were saved: the database stays consistent, and the orders come back with their unfilled quantity when the books are rebuilt on restart.

## API

All prices and money amounts are **integer cents** (`15025` is $150.25). The order request names its price `price_cents`, so a client sending dollars is rejected rather than trading at a hundredth of the price.

| Method | Path | Auth | Description |
|---|---|---|---|
| GET | `/health` | | Health check |
| GET | `/tickers` | | Symbols with an order book |
| GET | `/book?symbol=AAPL` | | Order book snapshot and spread |
| GET | `/current-prices` | | Best bid per symbol |
| GET | `/trades?symbol=AAPL&limit=50&users=1` | | Recent trades, newest first; `users=1` for only trades involving a real user |
| GET | `/candles?symbol=AAPL&interval=1m&limit=120` | | OHLCV candles (`5s`, `15s`, `1m`, `5m`, `15m`), oldest first |
| GET | `/leaderboard` | | Top 50 traders by total P&L |
| POST | `/auth/register`, `/auth/login` | | Create an account / log in, returns a JWT |
| GET | `/auth/me`, `/auth/profile` | JWT | Current user |
| GET | `/auth/stock-ownership` | JWT | Shares available to sell |
| POST | `/order` | JWT | Place a limit order (`symbol`, `isBuy`, `price_cents`, `quantity`) |
| POST | `/orders/:id/cancel` | JWT | Cancel an open order |
| GET | `/orders/active`, `/orders/history` | JWT | Open orders / last 50 orders |
| GET | `/profit-loss` | JWT | Realized profit, loss and net |

## Tech stack

- **Backend:** Go 1.25, Gin, PostgreSQL (`lib/pq`), golang-jwt, bcrypt
- **Frontend:** React 19, React Router 7, Vite 8, hand-written SVG charts
- **Hosting:** Render (API), Supabase (PostgreSQL), Vercel (frontend)

## Project structure

```text
├── cmd/api/                  # main.go: service wiring, startup, server start
├── internal/
│   ├── api/                  # REST handlers, auth, CORS
│   ├── database/             # Connection, schema and migrations
│   ├── engine/               # Matching engine, tests and benchmarks
│   ├── marketmaker/          # Market-maker bots
│   ├── models/               # Request / response types
│   ├── oracle/               # Twelve Data price feed
│   └── services/             # Orders, users, settlement, ledger, leaderboard
└── nexus-ui/                 # React frontend
    └── src/
        ├── pages/            # Trading, portfolio and leaderboard pages
        ├── components/       # Shared UI (modal, header, logo) and trading/ panels
        ├── hooks/            # Polling hooks: market data, orders, P&L, holdings
        ├── context/          # Auth provider and useAuth
        └── index.css         # Design tokens and component styles
```

## Running locally

### Prerequisites
- Go 1.25+
- Node.js 20+
- PostgreSQL 14+

### Setup

1. **Clone the repository**
   ```bash
   git clone https://github.com/Andrebtk/Nexus---a-high-performance-matching-engine-in-GO.git
   cd Nexus---a-high-performance-matching-engine-in-GO
   ```

2. **Create the database** (tables and migrations are applied when the backend starts)
   ```bash
   createdb nexus
   ```

3. **Configure the backend**
   ```bash
   cp .env.example .env
   ```
   Set `JWT_SECRET` (required, e.g. `openssl rand -base64 48`) and `DATABASE_URL`. `TWELVEDATA_API_KEY` is optional.

4. **Start the backend** (port 8080)
   ```bash
   go run ./cmd/api
   ```

5. **Start the frontend** (port 5173), pointed at the local backend
   ```bash
   cd nexus-ui
   echo "VITE_API_URL=http://localhost:8080" > .env
   npm install
   npm run dev
   ```

### Tests

```bash
go test -race ./...
```

The settlement and ledger tests need a PostgreSQL database they can write to and are skipped without one:

```bash
createdb nexus_test
TEST_DATABASE_URL="postgres://localhost/nexus_test?sslmode=disable" go test ./internal/services/
```

They cover a full buy / sell / cancel cycle reconciling to the cent, rounding of average cost, idempotent retries, two servers settling at once, a failed settlement saving nothing, and the database rejecting an unbalanced journal.

[GitHub Actions](.github/workflows/ci.yml) runs all of this on every push, against a PostgreSQL service container, plus `gofmt`, `go vet`, and the frontend's lint and production build.

## Deploying

The live demo runs the API on **Render**, the database on **Supabase** and the frontend on **Vercel**. Tables and migrations are applied by the backend on startup, so a deploy needs no manual SQL. The first start on an older database converts all money columns to integer cents and writes each user an opening ledger balance, in one transaction.

### Backend (Render web service)

| Setting | Value |
|---|---|
| Root directory | *(repository root)* |
| Build command | `go build -o nexus ./cmd/api` |
| Start command | `./nexus` |
| Health check path | `/health` |

Environment variables:

| Variable | Value |
|---|---|
| `JWT_SECRET` | **Required.** A long random string (`openssl rand -base64 48`). The server refuses to start without it. Changing it logs everyone out. |
| `DATABASE_URL` | Supabase connection string, with `?sslmode=require` |
| `TWELVEDATA_API_KEY` | Optional. Without it the bots quote around fixed prices. |
| `ALLOWED_ORIGIN` | Optional. Comma-separated frontend origins; defaults to `http://localhost:5173,https://nexus-trading-app.vercel.app` |

Render sets `PORT` itself. Gin runs in release mode unless `GIN_MODE` is set.

### Frontend (Vercel)

| Setting | Value |
|---|---|
| Root directory | `nexus-ui` |
| Framework preset | Vite |
| Environment variable | `VITE_API_URL` = your Render URL (optional; defaults to the live backend) |

`nexus-ui/vercel.json` rewrites every path to `index.html`, so links such as `/leaderboard` work on a refresh.

## Known limitations

- Fills matched in memory but not yet settled are dropped if the server stops, or if the database is unreachable for all 5 settlement attempts. The database stays consistent, and the order book is rebuilt from it on restart.
- Removing an empty price level is O(N) over the sorted price slice.
- The UI polls the API every second; a WebSocket feed would cut latency and load.
- Candles only include time buckets that have trades, so periods when the free-tier server was asleep are skipped rather than drawn flat.
- Only limit orders are supported.

## License

MIT
