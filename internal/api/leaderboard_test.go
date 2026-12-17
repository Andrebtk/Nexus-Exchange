package api

import (
	"Nexus/internal/services"
	"testing"
)

func TestBuildLeaderboard(t *testing.T) {
	prices := map[string]int64{"AAPL": 150_00}
	price := func(symbol string) (int64, bool) {
		p, ok := prices[symbol]
		return p, ok
	}

	traders := []services.TraderAccount{
		// Sold for a $50 profit, all cash.
		{Username: "cashed_out", Cash: 1050_00, RealizedPL: 50_00, FilledOrders: 2},
		// Bought 2 AAPL at $140 (cost $280), now worth $300; $20 reserved for an open buy.
		{Username: "holder", Cash: 700_00, ReservedCash: 20_00, FilledOrders: 1,
			Holdings: map[string]int{"AAPL": 2}, CostBasis: map[string]int64{"AAPL": 280_00}},
		// Lost $30. Holds a symbol with no market price: valued at cost.
		{Username: "loser", Cash: 870_00, RealizedPL: -30_00, FilledOrders: 3,
			Holdings: map[string]int{"XYZ": 1}, CostBasis: map[string]int64{"XYZ": 100_00}},
	}

	got := buildLeaderboard(traders, price)
	want := []struct {
		name                  string
		total, realized, unrl int64
	}{
		{"cashed_out", 50_00, 50_00, 0},
		{"holder", 20_00, 0, 20_00},
		{"loser", -30_00, -30_00, 0},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d", len(got), len(want))
	}
	for i, w := range want {
		e := got[i]
		if e.Rank != i+1 || e.Username != w.name || e.TotalPL != w.total || e.RealizedPL != w.realized || e.UnrealizedPL != w.unrl {
			t.Errorf("entry %d = %+v, want rank %d %s total %d realized %d unrealized %d", i, e, i+1, w.name, w.total, w.realized, w.unrl)
		}
	}
	if got[0].ReturnPct != 5 {
		t.Errorf("return = %v%%, want 5%%", got[0].ReturnPct)
	}
}
