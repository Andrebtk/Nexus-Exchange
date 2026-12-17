package engine

import (
	"io"
	"log"
	"math/rand"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
)

// Benchmarks for the matching engine.
//
// BenchmarkRouteOrder measures the full engine path: matching plus handing
// every fill to the settlement goroutine over a channel (with no database
// behind it). BenchmarkMatching measures the order book alone, without the
// exchange or settlement.
//
// Each run gets a fresh exchange seeded with resting liquidity, so results do
// not depend on how many calibration passes ran before. The order flow is
// balanced: half the orders cross the spread (take liquidity) and half rest
// inside a fixed price band (add liquidity), so roughly half the volume trades
// and the book stays small instead of growing with every order.
//
// Run with:
//
//	go test -run '^$' -bench . -benchmem ./internal/engine/

const (
	benchMid         = 100
	benchBand        = 5       // passive orders rest within benchBand of the mid
	benchTemplates   = 1 << 16 // pre-generated order shapes, reused in a ring
	benchSeedPerSide = 500     // resting orders per side per symbol before timing
)

var benchSymbols = []string{"AAPL", "MSFT", "TSLA", "NVDA"}

// orderTemplate holds the parameters of one order. A fresh *Order is built
// from it on every iteration, because the engine keeps resting orders and
// mutates their quantity.
type orderTemplate struct {
	symbol   string
	isBuy    bool
	quantity int
	price    uint64
}

func makeTemplates(symbols []string, seed int64) []orderTemplate {
	rng := rand.New(rand.NewSource(seed))
	templates := make([]orderTemplate, benchTemplates)
	for i := range templates {
		isBuy := rng.Intn(2) == 0
		var price uint64
		if rng.Intn(2) == 0 {
			// Aggressive: cross the whole band, so it trades with what rests.
			price = benchMid - benchBand
			if isBuy {
				price = benchMid + benchBand - 1
			}
		} else {
			// Passive: rest on its own side of the mid.
			price = uint64(benchMid + rng.Intn(benchBand))
			if isBuy {
				price = uint64(benchMid - benchBand + rng.Intn(benchBand))
			}
		}
		templates[i] = orderTemplate{
			symbol:   symbols[rng.Intn(len(symbols))],
			isBuy:    isBuy,
			quantity: 1 + rng.Intn(100),
			price:    price,
		}
	}
	return templates
}

// seedBook places resting liquidity on both sides of every symbol through
// place and returns the total seeded quantity.
func seedBook(symbols []string, place func(*Order)) int64 {
	rng := rand.New(rand.NewSource(42))
	var seeded int64
	id := 0
	for _, sym := range symbols {
		for i := 0; i < benchSeedPerSide; i++ {
			for _, isBuy := range []bool{true, false} {
				price := uint64(benchMid + rng.Intn(benchBand))
				if isBuy {
					price = uint64(benchMid - benchBand + rng.Intn(benchBand))
				}
				q := 1 + rng.Intn(100)
				seeded += int64(q)
				id++
				place(&Order{Id: "seed_" + strconv.Itoa(id), UserID: "1", Symbol: sym, IsBuy: isBuy, Quantity: q, Price: price})
			}
		}
	}
	return seeded
}

// newBenchExchange returns an exchange with no database services, seeded with
// resting liquidity. It returns the seeded quantity.
func newBenchExchange(symbols []string) (*Exchange, int64) {
	ex := NewExchange(nil, nil, nil, nil)
	return ex, seedBook(symbols, ex.RouteOrder)
}

// newBenchBooks returns one seeded order book per symbol, with no exchange or
// settlement around them.
func newBenchBooks(symbols []string) (map[string]*OrderBook, int64) {
	books := make(map[string]*OrderBook, len(symbols))
	for _, sym := range symbols {
		books[sym] = NewOrderBook()
	}
	seeded := seedBook(symbols, func(o *Order) { books[o.Symbol].ProcessOrder(o) })
	return books, seeded
}

func newOrder(t orderTemplate, id uint64) *Order {
	return &Order{
		Id:       strconv.FormatUint(id, 10),
		UserID:   "1",
		Symbol:   t.symbol,
		IsBuy:    t.isBuy,
		Quantity: t.quantity,
		Price:    t.price,
	}
}

// reportBook checks every book is still valid and reports how much of the
// submitted quantity traded and how many orders are left resting.
func reportBook(b *testing.B, book func(string) *OrderBook, symbols []string, submitted int64) {
	b.Helper()
	var restingQty, restingOrders int64
	for _, sym := range symbols {
		ob := book(sym)
		bids, asks := ob.Snapshot()
		if len(bids) > 0 && len(asks) > 0 && bids[0].Price >= asks[0].Price {
			b.Fatalf("%s book is crossed: best bid %d >= best ask %d", sym, bids[0].Price, asks[0].Price)
		}
		for _, l := range bids {
			restingQty += int64(l.Quantity)
		}
		for _, l := range asks {
			restingQty += int64(l.Quantity)
		}
		ob.mu.RLock()
		restingOrders += int64(len(ob.orders))
		ob.mu.RUnlock()
	}
	// Every traded share leaves the book twice: once from the buyer, once from the seller.
	traded := float64(submitted-restingQty) / 2
	b.ReportMetric(100*traded/float64(submitted), "%traded")
	b.ReportMetric(float64(restingOrders), "resting-orders")
}

func BenchmarkRouteOrder(b *testing.B) {
	log.SetOutput(io.Discard)
	b.Cleanup(func() { log.SetOutput(os.Stderr) })

	// One goroutine: the latency of matching one order.
	b.Run("sequential", func(b *testing.B) {
		templates := makeTemplates(benchSymbols, 1)
		ex, submitted := newBenchExchange(benchSymbols)
		b.ReportAllocs()
		b.ResetTimer()

		for i := 0; i < b.N; i++ {
			t := templates[i%benchTemplates]
			submitted += int64(t.quantity)
			ex.RouteOrder(newOrder(t, uint64(i)))
		}

		b.StopTimer()
		reportBook(b, ex.GetOrderBook, benchSymbols, submitted)
	})

	// Many goroutines (like concurrent API requests). With one symbol every
	// order contends for the same book lock; with four, books match in parallel.
	for _, symbols := range [][]string{benchSymbols[:1], benchSymbols} {
		b.Run("parallel-"+strconv.Itoa(len(symbols))+"-symbols", func(b *testing.B) {
			templates := makeTemplates(symbols, 1)
			ex, seeded := newBenchExchange(symbols)
			var submitted atomic.Int64
			submitted.Add(seeded)
			var worker atomic.Uint64
			b.ReportAllocs()
			b.ResetTimer()

			b.RunParallel(func(pb *testing.PB) {
				// Each goroutine walks the templates from its own offset and
				// builds unique IDs locally, so the harness shares no counters.
				w := worker.Add(1)
				next := w << 40
				idx := int(w*7919) % benchTemplates
				var local int64
				for pb.Next() {
					t := templates[idx]
					idx = (idx + 1) % benchTemplates
					local += int64(t.quantity)
					ex.RouteOrder(newOrder(t, next))
					next++
				}
				submitted.Add(local)
			})

			b.StopTimer()
			reportBook(b, ex.GetOrderBook, symbols, submitted.Load())
		})
	}
}

func BenchmarkMatching(b *testing.B) {
	// One goroutine: matching latency of the order book alone.
	b.Run("sequential", func(b *testing.B) {
		templates := makeTemplates(benchSymbols, 1)
		books, submitted := newBenchBooks(benchSymbols)
		b.ReportAllocs()
		b.ResetTimer()

		for i := 0; i < b.N; i++ {
			t := templates[i%benchTemplates]
			submitted += int64(t.quantity)
			books[t.symbol].ProcessOrder(newOrder(t, uint64(i)))
		}

		b.StopTimer()
		reportBook(b, func(s string) *OrderBook { return books[s] }, benchSymbols, submitted)
	})

	for _, symbols := range [][]string{benchSymbols[:1], benchSymbols} {
		b.Run("parallel-"+strconv.Itoa(len(symbols))+"-symbols", func(b *testing.B) {
			templates := makeTemplates(symbols, 1)
			books, seeded := newBenchBooks(symbols)
			var submitted atomic.Int64
			submitted.Add(seeded)
			var worker atomic.Uint64
			b.ReportAllocs()
			b.ResetTimer()

			b.RunParallel(func(pb *testing.PB) {
				w := worker.Add(1)
				next := w << 40
				idx := int(w*7919) % benchTemplates
				var local int64
				for pb.Next() {
					t := templates[idx]
					idx = (idx + 1) % benchTemplates
					local += int64(t.quantity)
					books[t.symbol].ProcessOrder(newOrder(t, next))
					next++
				}
				submitted.Add(local)
			})

			b.StopTimer()
			reportBook(b, func(s string) *OrderBook { return books[s] }, symbols, submitted.Load())
		})
	}
}
