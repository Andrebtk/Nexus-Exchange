# Nexus — High-Performance Matching Engine

A full-stack exchange simulator featuring a high-performance Go limit-order-book matching engine (FIFO price-time priority) with a REST API, PostgreSQL persistence, a live price oracle (Twelve Data), background market-maker bots, and a React trading UI.


Live: https://nexus-trading-app.vercel.app/
## Features

### Core Trading Engine
- **Limit Order Book**: Strict FIFO price-time priority matching engine, one book per symbol with its own lock so symbols match in parallel.
- **Order Management**: Limit orders with partial fills, cancellation with refunds, self-trade prevention.
- **Cost-Basis & P&L**: Average-cost basis per user and symbol, with realized P&L on every sell.
- **Live Price Oracle**: Real-time market data feed powered by Twelve Data.
- **Market-Maker Bots**: Automated background bots providing liquidity based on oracle prices.

### Frontend & UI
- **Modern Stack**: React 19, React Router, Vite 8.
- **Charting**: High-performance data visualization using Recharts (D3 under the hood).
- **Live Data**: The order book, chart and portfolio refresh by polling the REST API.

### Backend Infrastructure
- **Go Backend**: Gin HTTP server; the matching core starts at `Exchange.RouteOrder` in `internal/engine/exchange.go`.
- **PostgreSQL**: Persistence for users, orders (with filled quantity), holdings and transactions; the in-memory books are rebuilt from open orders on startup.
- **Security**: JWT auth (HS256), bcrypt passwords, per-user authorization on every order endpoint, failed-login limiting, CORS allow-list.

## 🏗️ Architecture

Orders enter through `Exchange.RouteOrder`, which matches them in the symbol's order book. Each fill is queued to a settlement worker that updates balances, holdings and order status in PostgreSQL.

- **OrderBook**: Sorted `bidPrices`/`askPrices` slices pointing to per-price `Limit` containers, guarded by a per-book lock.
- **Limit**: Holds an `OrderQueue` (doubly linked list) enforcing FIFO priority.
- **Settlement**: A single worker applies fills in order; balances are reserved when a buy is placed and refunded on better fills or cancellation.
- **Oracle**: Caches Twelve Data prices that the market-maker bots quote around.

## 🛠️ Technology Stack

- **Backend**: Go, Gin (REST), PostgreSQL
- **Frontend**: React 19, React Router, Vite 8, Recharts

## 📂 Project Structure

```text
├── cmd/api/                 # main.go — service wiring, market-maker bots, server start
├── internal/
│   ├── api/                 # REST handlers and auth (handlers.go, auth_handlers.go)
│   ├── database/            # Connection, schema and migrations (database.go)
│   ├── engine/              # Matching core (exchange.go, orderbook.go, limit.go)
│   ├── models/              # Request/response types (postgres_user.go)
│   ├── oracle/              # Twelve Data live price feed (oracle.go)
│   └── services/            # Orders, users, cost basis, transactions
├── nexus-ui/                # Frontend application
│   ├── src/pages/           # Trading and profile pages
│   ├── src/components/      # UI components (trading/ holds the trading page parts)
│   ├── src/hooks/           # Data-fetching hooks (market data, P&L, holdings)
│   └── src/context/         # Auth provider and useAuth hook
```

## 🚀 Getting Started

### Prerequisites
- Go 1.20+
- Node.js 18+
- PostgreSQL 14+

### Installation & Setup

1. **Clone the repository:**
   ```bash
   git clone https://github.com/Andrebtk/Nexus---a-high-performance-matching-engine-in-GO.git
   cd Nexus---a-high-performance-matching-engine-in-GO
   ```

2. **Database Setup:**
   ```bash
   createdb nexus
   # Tables and migrations are applied automatically when the backend starts
   ```

3. **Environment Configuration:**
   ```bash
   cp .env.example .env
   # Set JWT_SECRET (required), DATABASE_URL, and optionally TWELVEDATA_API_KEY
   ```

4. **Run Backend:**
   ```bash
   go run cmd/api/main.go
   ```

5. **Run Frontend:**
   ```bash
   cd nexus-ui
   npm install
   npm run dev
   ```

## 🚧 Known Limitations / Roadmap
- Settlement of a fill is several Postgres statements rather than one transaction, and fills queued in memory are lost if the server stops mid-way.
- Price-level removal in `orderbook.go` is O(N) over the sorted price slice.
- Prices are whole dollars; money is stored as `DECIMAL` but computed as `float64`.
- The UI polls the API; a WebSocket feed would cut latency and load.

## 📄 License
This project is licensed under the MIT License.

## Contact

For questions or support, please open an issue on GitHub.
