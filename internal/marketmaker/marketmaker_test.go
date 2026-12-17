package marketmaker

import (
	"math"
	"testing"
	"time"

	"Nexus/internal/engine"
)

// Ten simulated minutes of one bot against a fixed reference price.
func TestBotMakesASmoothMarket(t *testing.T) {
	ex := engine.NewExchange(nil)
	const ref = 330_00
	b := New(ex, "AAPL", 150_00, func() (int64, bool) { return ref, true }, 1)

	start := time.Unix(1_700_000_000, 0)
	for i := range 600 {
		b.Step(start.Add(time.Duration(i) * time.Second))

		bids, asks := ex.GetOrderBook("AAPL").Snapshot()
		if len(bids) > 0 && len(asks) > 0 && bids[0].Price >= asks[0].Price {
			t.Fatalf("tick %d: book is crossed, bid %d >= ask %d", i, bids[0].Price, asks[0].Price)
		}
		if len(bids) > quotesPerSide+1 || len(asks) > quotesPerSide+1 {
			t.Fatalf("tick %d: %d bid and %d ask levels; stale quotes are piling up", i, len(bids), len(asks))
		}
	}

	trades := ex.RecentTrades("AAPL", 10_000, false)
	if len(trades) < 200 {
		t.Fatalf("only %d trades in 10 minutes", len(trades))
	}
	prices := map[uint64]bool{}
	wholeDollars := 0
	for _, tr := range trades {
		prices[tr.Price] = true
		if tr.Price%100 == 0 {
			wholeDollars++
		}
		// Trades stay close to the reference price.
		if math.Abs(float64(tr.Price)-ref)/ref > 0.01 {
			t.Fatalf("trade at %d is more than 1%% from the reference %d", tr.Price, ref)
		}
	}
	if len(prices) < 50 || wholeDollars > len(trades)/5 {
		t.Errorf("%d distinct prices and %d of %d trades on whole dollars; want prices in cents", len(prices), wholeDollars, len(trades))
	}

	t.Logf("%d trades at %d distinct prices", len(trades), len(prices))
}
