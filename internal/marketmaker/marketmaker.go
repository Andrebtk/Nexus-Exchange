// Package marketmaker runs the bots that give every symbol a live market.
package marketmaker

import (
	"fmt"
	"math"
	"math/rand"
	"sync/atomic"
	"time"

	"Nexus/internal/engine"
)

// Tuning, mostly in basis points of the price so every symbol behaves alike
// whatever its price (1 bp of $330 is 3.3 cents).
const (
	tickInterval  = time.Second
	volatilityBps = 2.0  // standard deviation of the fair price's move per tick
	pullToRef     = 0.02 // share of the gap to the reference price closed per tick
	snapPct       = 2.0  // a gap bigger than this (e.g. after downtime) jumps straight to the reference
	quotesPerSide = 6    // resting quotes kept on each side
	minOffsetBps  = 1.0  // closest a quote sits to the fair price
	maxOffsetBps  = 10.0 // furthest a new quote sits from the fair price
	staleBps      = 15.0 // quotes further than this from the fair price are cancelled
	quoteLifetime = 20 * time.Second
	takerChance   = 0.35 // chance per tick of an order that crosses the spread
	takerReachBps = 15.0 // how far through the book a crossing order may trade
	maxQuoteQty   = 15
	maxTakerQty   = 10
)

// lastOrderID hands out bot order IDs. They are negative so they never clash
// with database order IDs, and they let a bot cancel its own quotes.
var lastOrderID atomic.Int64

// Bot makes a market in one symbol. It keeps a fair price that moves in small
// random cent steps and is pulled towards a reference price (the live price
// from the oracle). Around it, it keeps a few resting quotes on each side, and
// on some ticks it sends an order that crosses the spread: that is what trades.
// The result is a price that drifts smoothly in cents, so candles have real
// bodies and wicks.
type Bot struct {
	ex     *engine.Exchange
	symbol string
	ref    func() (cents int64, ok bool)
	rng    *rand.Rand

	fair   int64 // cents
	quotes []quote
}

type quote struct {
	id     int
	price  int64
	isBuy  bool
	placed time.Time
}

// New creates a bot for symbol. ref returns the reference price in cents;
// fallback is used until ref has a price. The fair price starts at the last
// trade, if there is one, so the chart carries on smoothly after a restart.
func New(ex *engine.Exchange, symbol string, fallback int64, ref func() (int64, bool), seed int64) *Bot {
	b := &Bot{ex: ex, symbol: symbol, ref: ref, rng: rand.New(rand.NewSource(seed)), fair: fallback}
	if p, ok := ex.LastPrice(symbol); ok {
		b.fair = int64(p)
	} else if p, ok := ref(); ok {
		b.fair = p
	}
	return b
}

// Run steps the bot every tickInterval, forever.
func (b *Bot) Run() {
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	for now := range ticker.C {
		b.Step(now)
	}
}

// Step moves the fair price, refreshes the quotes and maybe crosses the spread.
func (b *Bot) Step(now time.Time) {
	b.moveFair()
	b.dropStaleQuotes(now)
	b.topUpQuotes(now)
	if b.rng.Float64() < takerChance {
		b.cross(now)
	}
}

func (b *Bot) bps(x float64) float64 { return float64(b.fair) * x / 10_000 }

// moveFair takes one random step, pulled towards the reference price.
func (b *Bot) moveFair() {
	if ref, ok := b.ref(); ok && ref > 0 {
		gap := float64(ref - b.fair)
		if math.Abs(gap) > float64(ref)*snapPct/100 {
			b.fair = ref
			return
		}
		b.fair += int64(math.Round(gap*pullToRef + b.rng.NormFloat64()*b.bps(volatilityBps)))
	} else {
		b.fair += int64(math.Round(b.rng.NormFloat64() * b.bps(volatilityBps)))
	}
	b.fair = max(b.fair, 1_00)
}

// dropStaleQuotes cancels quotes that are old or have drifted far from the
// fair price, and forgets quotes that have been filled.
func (b *Bot) dropStaleQuotes(now time.Time) {
	kept := b.quotes[:0]
	for _, q := range b.quotes {
		far := math.Abs(float64(q.price-b.fair)) > b.bps(staleBps)
		if far || now.Sub(q.placed) > quoteLifetime {
			b.ex.CancelOrder(b.symbol, q.id) // fails harmlessly if it already filled
			continue
		}
		if b.resting(q) {
			kept = append(kept, q)
		}
	}
	b.quotes = kept
}

// resting reports whether a quote is still in the book, rather than filled.
func (b *Bot) resting(q quote) bool {
	ob := b.ex.GetOrderBook(b.symbol)
	if ob == nil {
		return false
	}
	return ob.Has(q.id)
}

// topUpQuotes places new quotes until each side has quotesPerSide.
func (b *Bot) topUpQuotes(now time.Time) {
	var bids, asks int
	for _, q := range b.quotes {
		if q.isBuy {
			bids++
		} else {
			asks++
		}
	}
	for ; bids < quotesPerSide; bids++ {
		b.quote(true, now)
	}
	for ; asks < quotesPerSide; asks++ {
		b.quote(false, now)
	}
}

func (b *Bot) quote(isBuy bool, now time.Time) {
	offset := max(1, int64(math.Round(b.bps(minOffsetBps+b.rng.Float64()*(maxOffsetBps-minOffsetBps)))))
	price := b.fair + offset
	if isBuy {
		price = b.fair - offset
	}
	if price <= 0 {
		return
	}
	id := b.place(isBuy, price, b.rng.Intn(maxQuoteQty)+1, now)
	b.quotes = append(b.quotes, quote{id: id, price: price, isBuy: isBuy, placed: now})
}

// cross sends an immediate-or-cancel order that trades against the best
// quotes on the other side, up to takerReachBps from the fair price.
func (b *Bot) cross(now time.Time) {
	isBuy := b.rng.Intn(2) == 0
	reach := max(1, int64(math.Round(b.bps(takerReachBps))))
	price := b.fair - reach
	if isBuy {
		price = b.fair + reach
	}
	if price <= 0 {
		return
	}
	id := b.place(isBuy, price, b.rng.Intn(maxTakerQty)+1, now)
	b.ex.CancelOrder(b.symbol, id) // whatever did not trade is not left in the book
}

func (b *Bot) place(isBuy bool, price int64, qty int, now time.Time) int {
	id := int(lastOrderID.Add(-1))
	b.ex.RouteOrder(&engine.Order{
		Id:        fmt.Sprintf("bot_%s_%d", b.symbol, -id),
		UserID:    engine.BotUserID,
		Symbol:    b.symbol,
		IsBuy:     isBuy,
		Quantity:  qty,
		Price:     uint64(price),
		TimeStamp: now,
		DBOrderID: id,
	})
	return id
}
