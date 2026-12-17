package api

import (
	"Nexus/internal/services"
	"testing"
)

func TestBuildLeaderboard(t *testing.T) {
	prices := map[string]float64{"AAPL": 150}
	price := func(symbol string, avg float64) float64 {
		if p, ok := prices[symbol]; ok {
			return p
		}
		return avg
	}

	traders := []services.TraderAccount{
		// Sold for a $50 profit, all cash.
		{Username: "cashed_out", Cash: 1050, RealizedPL: 50, FilledOrders: 2},
		// Bought 2 AAPL at 140 (cost 280), now worth 300; $20 reserved for an open buy.
		{Username: "holder", Cash: 700, ReservedCash: 20, FilledOrders: 1,
			Holdings: map[string]int{"AAPL": 2}, AverageCost: map[string]float64{"AAPL": 140}},
		// Lost $30. Holds a symbol with no market price: valued at cost.
		{Username: "loser", Cash: 870, RealizedPL: -30, FilledOrders: 3,
			Holdings: map[string]int{"XYZ": 1}, AverageCost: map[string]float64{"XYZ": 100}},
	}

	got := buildLeaderboard(traders, price)
	want := []struct {
		name                  string
		total, realized, unrl float64
	}{
		{"cashed_out", 50, 50, 0},
		{"holder", 20, 0, 20},
		{"loser", -30, -30, 0},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d", len(got), len(want))
	}
	for i, w := range want {
		e := got[i]
		if e.Rank != i+1 || e.Username != w.name || e.TotalPL != w.total || e.RealizedPL != w.realized || e.UnrealizedPL != w.unrl {
			t.Errorf("entry %d = %+v, want rank %d %s total %.0f realized %.0f unrealized %.0f", i, e, i+1, w.name, w.total, w.realized, w.unrl)
		}
	}
	if got[0].ReturnPct != 5 {
		t.Errorf("return = %v%%, want 5%%", got[0].ReturnPct)
	}
}
