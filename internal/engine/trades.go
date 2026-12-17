package engine

import (
	"sync"
	"time"
)

// Trade is one fill: Quantity shares of Symbol changed hands at Price.
// Side is the aggressor's side ("buy" when an incoming buy order lifted an
// ask, "sell" when an incoming sell order hit a bid). User is true when a
// real user, not a market-maker bot, was on at least one side.
type Trade struct {
	ID       int64     `json:"id"`
	Symbol   string    `json:"symbol"`
	Price    uint64    `json:"price"` // cents
	Quantity int       `json:"quantity"`
	Side     string    `json:"side"`
	User     bool      `json:"user"`
	Time     time.Time `json:"time"`
}

// Candle summarises the trades in one time bucket. Time is the bucket's
// start as a Unix timestamp in seconds.
type Candle struct {
	Time   int64  `json:"time"`
	Open   uint64 `json:"open"` // prices in cents
	High   uint64 `json:"high"`
	Low    uint64 `json:"low"`
	Close  uint64 `json:"close"`
	Volume int    `json:"volume"`
}

// maxTapeTrades is how many trades each symbol keeps in memory. Older trades
// are dropped from memory (they stay in the database).
const maxTapeTrades = 50_000

// tradeTape is the recent trade history of one symbol, oldest first. It has
// its own lock so reading it never blocks matching on the order book.
type tradeTape struct {
	mu     sync.RWMutex
	trades []Trade
}

func (t *tradeTape) add(tr Trade) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.trades) >= maxTapeTrades {
		// Drop the oldest half in one copy rather than shifting on every trade.
		n := copy(t.trades, t.trades[len(t.trades)/2:])
		t.trades = t.trades[:n]
	}
	t.trades = append(t.trades, tr)
}

// recent returns up to limit trades, newest first. With usersOnly, trades
// between bots are skipped.
func (t *tradeTape) recent(limit int, usersOnly bool) []Trade {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]Trade, 0, min(limit, len(t.trades)))
	for i := len(t.trades) - 1; i >= 0 && len(out) < limit; i-- {
		if !usersOnly || t.trades[i].User {
			out = append(out, t.trades[i])
		}
	}
	return out
}

// candles groups trades into buckets of the given interval and returns the
// last limit buckets that contain trades, oldest first. Buckets with no trades
// are left out rather than drawn as flat candles, so time when the server was
// asleep doesn't flatten the chart.
func (t *tradeTape) candles(interval time.Duration, limit int) []Candle {
	secs := int64(interval / time.Second)
	if secs <= 0 || limit <= 0 {
		return []Candle{}
	}

	t.mu.RLock()
	defer t.mu.RUnlock()

	// Walk backwards from the newest trade so only the needed buckets are built.
	out := make([]Candle, 0, limit)
	for i := len(t.trades) - 1; i >= 0; i-- {
		tr := t.trades[i]
		bucket := tr.Time.Unix() / secs * secs
		if n := len(out); n > 0 && out[n-1].Time == bucket {
			c := &out[n-1]
			c.Open = tr.Price // earlier trade in the same bucket
			c.High = max(c.High, tr.Price)
			c.Low = min(c.Low, tr.Price)
			c.Volume += tr.Quantity
			continue
		}
		if len(out) == limit {
			break
		}
		out = append(out, Candle{Time: bucket, Open: tr.Price, High: tr.Price, Low: tr.Price, Close: tr.Price, Volume: tr.Quantity})
	}

	// Built newest first; return oldest first.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// RecentTrades returns up to limit of a symbol's latest trades, newest first.
// With usersOnly, only trades that involve a real user are returned.
func (e *Exchange) RecentTrades(symbol string, limit int, usersOnly bool) []Trade {
	if tape := e.getTape(symbol); tape != nil {
		return tape.recent(limit, usersOnly)
	}
	return []Trade{}
}

// LastPrice returns the price of a symbol's latest trade.
func (e *Exchange) LastPrice(symbol string) (uint64, bool) {
	if t := e.RecentTrades(symbol, 1, false); len(t) == 1 {
		return t[0].Price, true
	}
	return 0, false
}

// Candles returns up to limit candles of a symbol's trades, oldest first.
func (e *Exchange) Candles(symbol string, interval time.Duration, limit int) []Candle {
	if tape := e.getTape(symbol); tape != nil {
		return tape.candles(interval, limit)
	}
	return []Candle{}
}

// LoadTrades adds trades from the database to the in-memory tapes at startup.
// Trades must be in the order they happened, and loaded before any new order
// is routed.
func (e *Exchange) LoadTrades(trades []Trade) {
	for _, tr := range trades {
		e.getOrCreateBook(tr.Symbol)
		e.getTape(tr.Symbol).add(tr)
		if tr.ID > e.tradeSeq.Load() {
			e.tradeSeq.Store(tr.ID)
		}
	}
}

func (e *Exchange) getTape(symbol string) *tradeTape {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.tapes[symbol]
}
