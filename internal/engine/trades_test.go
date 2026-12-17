package engine

import (
	"testing"
	"time"
)

func TestRouteOrderRecordsTrades(t *testing.T) {
	ex := NewExchange(nil, nil, nil, nil)
	ex.RouteOrder(&Order{Id: "s1", UserID: "1", Symbol: "AAPL", IsBuy: false, Quantity: 5, Price: 101})
	ex.RouteOrder(&Order{Id: "s2", UserID: "1", Symbol: "AAPL", IsBuy: false, Quantity: 5, Price: 102})
	// Buys 5 @ 101 and 2 @ 102: two trades, aggressor side "buy".
	ex.RouteOrder(&Order{Id: "b1", UserID: "2", Symbol: "AAPL", IsBuy: true, Quantity: 7, Price: 105})

	trades := ex.RecentTrades("AAPL", 10, false)
	if len(trades) != 2 {
		t.Fatalf("got %d trades, want 2", len(trades))
	}
	newest, oldest := trades[0], trades[1]
	if oldest.Price != 101 || oldest.Quantity != 5 || newest.Price != 102 || newest.Quantity != 2 {
		t.Errorf("trades = %+v, want 5@101 then 2@102", trades)
	}
	if newest.Side != "buy" || newest.ID <= oldest.ID {
		t.Errorf("newest trade = %+v, want side buy and a higher ID", newest)
	}

	// A sell that hits the remaining bid... there is none, so no new trade.
	ex.RouteOrder(&Order{Id: "s3", UserID: "1", Symbol: "AAPL", IsBuy: false, Quantity: 1, Price: 200})
	if got := len(ex.RecentTrades("AAPL", 10, false)); got != 2 {
		t.Errorf("resting order created a trade: got %d trades", got)
	}
	if got := ex.RecentTrades("MSFT", 10, false); len(got) != 0 {
		t.Errorf("unknown symbol returned %d trades", len(got))
	}
}

func TestCandles(t *testing.T) {
	base := time.Unix(1_699_999_980, 0) // starts exactly on a minute
	tape := &tradeTape{}
	add := func(sec int, price uint64, qty int) {
		tape.add(Trade{Symbol: "AAPL", Price: price, Quantity: qty, Time: base.Add(time.Duration(sec) * time.Second)})
	}
	// Minute 0: 100, 104, 98, 101. Minute 1: none. Minute 2: 103, 102.
	add(1, 100, 1)
	add(10, 104, 2)
	add(20, 98, 3)
	add(59, 101, 4)
	add(125, 103, 5)
	add(170, 102, 6)

	got := tape.candles(time.Minute, 10)
	want := []Candle{
		{Time: base.Unix(), Open: 100, High: 104, Low: 98, Close: 101, Volume: 10},
		{Time: base.Unix() + 120, Open: 103, High: 103, Low: 102, Close: 102, Volume: 11},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d candles, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("candle %d = %+v, want %+v", i, got[i], want[i])
		}
	}

	if last := tape.candles(time.Minute, 1); len(last) != 1 || last[0] != want[1] {
		t.Errorf("limit 1 = %+v, want only the newest candle", last)
	}
	if empty := (&tradeTape{}).candles(time.Minute, 10); len(empty) != 0 {
		t.Errorf("empty tape gave %d candles", len(empty))
	}
}

func TestTapeDropsOldestWhenFull(t *testing.T) {
	tape := &tradeTape{}
	for i := 0; i < maxTapeTrades+10; i++ {
		tape.add(Trade{ID: int64(i)})
	}
	if n := len(tape.trades); n > maxTapeTrades {
		t.Fatalf("tape holds %d trades, max %d", n, maxTapeTrades)
	}
	if newest := tape.recent(1, false)[0].ID; newest != maxTapeTrades+9 {
		t.Errorf("newest trade ID = %d, want %d", newest, maxTapeTrades+9)
	}
}

func TestLoadTrades(t *testing.T) {
	ex := NewExchange(nil, nil, nil, nil)
	now := time.Now()
	ex.LoadTrades([]Trade{
		{ID: 40, Symbol: "TSLA", Price: 200, Quantity: 1, Side: "buy", Time: now.Add(-2 * time.Minute)},
		{ID: 41, Symbol: "TSLA", Price: 201, Quantity: 1, Side: "sell", Time: now.Add(-time.Minute)},
	})
	ex.RouteOrder(&Order{Id: "a", UserID: "1", Symbol: "TSLA", IsBuy: false, Quantity: 1, Price: 202})
	ex.RouteOrder(&Order{Id: "b", UserID: "2", Symbol: "TSLA", IsBuy: true, Quantity: 1, Price: 202})

	trades := ex.RecentTrades("TSLA", 10, false)
	if len(trades) != 3 || trades[0].ID != 42 || trades[2].ID != 40 {
		t.Errorf("trades = %+v, want new trade ID 42 after loaded IDs 40-41", trades)
	}
}

func TestUsersOnlyTrades(t *testing.T) {
	ex := NewExchange(nil, nil, nil, nil)
	// Bot against bot.
	ex.RouteOrder(&Order{Id: "1", UserID: botUserID, Symbol: "NVDA", IsBuy: false, Quantity: 1, Price: 120})
	ex.RouteOrder(&Order{Id: "2", UserID: botUserID, Symbol: "NVDA", IsBuy: true, Quantity: 1, Price: 120})
	// User buys from the bot.
	ex.RouteOrder(&Order{Id: "3", UserID: botUserID, Symbol: "NVDA", IsBuy: false, Quantity: 2, Price: 121})
	ex.RouteOrder(&Order{Id: "4", UserID: "7", Symbol: "NVDA", IsBuy: true, Quantity: 2, Price: 121})

	all := ex.RecentTrades("NVDA", 10, false)
	users := ex.RecentTrades("NVDA", 10, true)
	if len(all) != 2 || len(users) != 1 {
		t.Fatalf("got %d trades and %d user trades, want 2 and 1", len(all), len(users))
	}
	if users[0].Price != 121 || !users[0].User || all[1].User {
		t.Errorf("all = %+v, users = %+v", all, users)
	}
	if p, ok := ex.LastPrice("NVDA"); !ok || p != 121 {
		t.Errorf("LastPrice = %d, %v; want 121", p, ok)
	}
}
