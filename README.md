# Nexus — a limit order book matching engine in Go

Nexus is a full-stack stock exchange simulator. A Go matching engine fills limit orders by price-time priority, PostgreSQL keeps accounts and orders, market-maker bots provide liquidity around live prices, and a React trading terminal lets you trade with $1,000 of simulated cash.

**Live demo:** https://nexus-trading-app.vercel.app

> The backend runs on a free hosting plan and sleeps when idle. On a first visit it can take up to a minute to wake up; the chart and order book fill in on their own once it responds.

## Features

### Matching engine
- **Limit order book** with strict price-time (FIFO) priority, one book per symbol.
- **Per-symbol locking**: each book has its own lock, so orders on different symbols are matched in parallel.
- **Partial fills, cancellation and refunds**: buy orders reserve cash up front; better-priced fills and cancellations refund the difference.
- **Self-trade prevention**: an order that would match the same user's resting order is rejected.
- **Average-cost P&L**: cost basis per user and symbol, with realized profit and loss on every sell.
- **Market-maker bots** quote around prices from a [Twelve Data](https://twelvedata.com) feed (or fixed fallback prices without an API key).
- **Restart safe**: the in-memory books are rebuilt from open orders in PostgreSQL on startup.

### Trading UI
- Trading terminal with symbol tabs, best bid / ask / spread, a live mid-price chart, an order book with depth bars, and a limit order form.
- Open orders (with one-click cancel), account summary and positions on the same screen; a portfolio page with full order history.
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
| Order book only, 1 goroutine | 207 | ~4.8M |
| Order book only, 8 goroutines, 4 symbols | 201 | ~5.0M |
| Order book only, 8 goroutines, 1 symbol | 331 | ~3.0M |
| Full `RouteOrder` path, 1 goroutine | 345 | ~2.9M |
| Full `RouteOrder` path, 8 goroutines, 4 symbols | 419 | ~2.4M |

Every case uses 3 allocations (~190 bytes) per order. The full path includes handing each fill to the settlement goroutine. Run them with:

```bash
go test -run '^$' -bench . -benchmem ./internal/engine/
```

## Architecture

```text
React UI ──REST──▶ Gin API ──▶ Exchange.RouteOrder ──▶ OrderBook (one per symbol)
                     │                                      │ fills
                     ▼                                      ▼
                 PostgreSQL ◀──────────────────── settlement worker
```

- **Exchange** (`internal/engine/exchange.go`) routes each order to its symbol's book. Fills are queued, in order, to a single settlement worker that updates balances, holdings, P&L and order status.
- **OrderBook** keeps sorted `bidPrices` / `askPrices` slices that point to per-price **Limit** levels. Each level holds a doubly linked FIFO queue of orders.
- **Orders** are stored with their original quantity and a `filled_quantity`, so partial fills survive restarts.
- **Oracle** (`internal/oracle`) caches Twelve Data prices that the bots quote around.

## API

| Method | Path | Auth | Description |
|---|---|---|---|
| GET | `/health` | | Health check |
| GET | `/tickers` | | Symbols with an order book |
| GET | `/book?symbol=AAPL` | | Order book snapshot and spread |
| GET | `/current-prices` | | Best bid per symbol |
| POST | `/auth/register`, `/auth/login` | | Create an account / log in, returns a JWT |
| GET | `/auth/me`, `/auth/profile` | JWT | Current user |
| GET | `/auth/stock-ownership` | JWT | Shares available to sell |
| POST | `/order` | JWT | Place a limit order (`symbol`, `isBuy`, `price`, `quantity`) |
| POST | `/orders/:id/cancel` | JWT | Cancel an open order |
| GET | `/orders/active`, `/orders/history` | JWT | Open orders / last 50 orders |
| GET | `/profit-loss` | JWT | Realized profit, loss and net |

## Tech stack

- **Backend:** Go 1.25, Gin, PostgreSQL (`lib/pq`), golang-jwt, bcrypt
- **Frontend:** React 19, React Router 7, Vite 8, Recharts
- **Hosting:** Render (API), Supabase (PostgreSQL), Vercel (frontend)

## Project structure

```text
├── cmd/api/                  # main.go: service wiring, market-maker bots, server start
├── internal/
│   ├── api/                  # REST handlers, auth, CORS
│   ├── database/             # Connection, schema and migrations
│   ├── engine/               # Matching engine, tests and benchmarks
│   ├── models/               # Request / response types
│   ├── oracle/               # Twelve Data price feed
│   └── services/             # Orders, users, cost basis, transactions
└── nexus-ui/                 # React frontend
    └── src/
        ├── pages/            # Trading and portfolio pages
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

## Known limitations

- Settling a fill is several PostgreSQL statements rather than one transaction, and fills still queued in memory are lost if the server stops mid-way.
- Removing an empty price level is O(N) over the sorted price slice.
- Prices are whole dollars; money is stored as `DECIMAL` but computed as `float64`.
- The UI polls the API every second; a WebSocket feed would cut latency and load.
- Only limit orders are supported.

## License

MIT
