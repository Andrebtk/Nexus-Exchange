package api

import (
	"Nexus/internal/engine"
	"Nexus/internal/services"
	"log"
	"math"
	"net/http"
	"sort"

	"github.com/gin-gonic/gin"
)

// LeaderboardEntry is one ranked trader; money is in cents. Total P&L is
// equity minus the starting cash; it equals realized plus unrealized P&L.
type LeaderboardEntry struct {
	Rank         int     `json:"rank"`
	Username     string  `json:"username"`
	Equity       int64   `json:"equity"`
	TotalPL      int64   `json:"total_pl"`
	ReturnPct    float64 `json:"return_pct"`
	RealizedPL   int64   `json:"realized_pl"`
	UnrealizedPL int64   `json:"unrealized_pl"`
	FilledOrders int     `json:"filled_orders"`
}

const leaderboardSize = 50

// markPrice is what one share of a symbol is worth now, in cents: the best
// bid (what it could be sold for), else the last trade. ok is false when the
// symbol has neither.
func markPrice(ex *engine.Exchange, symbol string) (price int64, ok bool) {
	if ob := ex.GetOrderBook(symbol); ob != nil {
		if bids, _ := ob.Snapshot(); len(bids) > 0 {
			return int64(bids[0].Price), true
		}
	}
	if p, ok := ex.LastPrice(symbol); ok {
		return int64(p), true
	}
	return 0, false
}

// buildLeaderboard ranks traders by total P&L, best first, and keeps the top
// leaderboardSize. Ties go to the trader with more filled orders. Shares with
// no market price are valued at what they cost.
func buildLeaderboard(traders []services.TraderAccount, price func(symbol string) (int64, bool)) []LeaderboardEntry {
	entries := make([]LeaderboardEntry, 0, len(traders))
	for _, t := range traders {
		var positions, cost int64
		for symbol, qty := range t.Holdings {
			paid := t.CostBasis[symbol]
			if p, ok := price(symbol); ok {
				positions += int64(qty) * p
			} else {
				positions += paid
			}
			cost += paid
		}
		equity := t.Cash + t.ReservedCash + positions
		total := equity - services.StartingBalanceCents
		entries = append(entries, LeaderboardEntry{
			Username:     t.Username,
			Equity:       equity,
			TotalPL:      total,
			ReturnPct:    math.Round(float64(total)/float64(services.StartingBalanceCents)*10000) / 100,
			RealizedPL:   t.RealizedPL,
			UnrealizedPL: positions - cost,
			FilledOrders: t.FilledOrders,
		})
	}

	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].TotalPL != entries[j].TotalPL {
			return entries[i].TotalPL > entries[j].TotalPL
		}
		return entries[i].FilledOrders > entries[j].FilledOrders
	})
	if len(entries) > leaderboardSize {
		entries = entries[:leaderboardSize]
	}
	for i := range entries {
		entries[i].Rank = i + 1
	}
	return entries
}

// GetLeaderboardHandler returns the top traders by total P&L. Public: only
// usernames and P&L figures are exposed.
func GetLeaderboardHandler(ex *engine.Exchange, lb *services.LeaderboardService) gin.HandlerFunc {
	return func(c *gin.Context) {
		traders, err := lb.Traders()
		if err != nil {
			log.Printf("ERROR: Failed to load leaderboard: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load leaderboard"})
			return
		}
		entries := buildLeaderboard(traders, func(symbol string) (int64, bool) {
			return markPrice(ex, symbol)
		})
		c.JSON(http.StatusOK, gin.H{
			"starting_balance": services.StartingBalanceCents,
			"traders":          entries,
		})
	}
}
