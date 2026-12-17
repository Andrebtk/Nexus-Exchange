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

// LeaderboardEntry is one ranked trader. Total P&L is equity minus the
// starting cash; it equals realized plus unrealized P&L.
type LeaderboardEntry struct {
	Rank         int     `json:"rank"`
	Username     string  `json:"username"`
	Equity       float64 `json:"equity"`
	TotalPL      float64 `json:"total_pl"`
	ReturnPct    float64 `json:"return_pct"`
	RealizedPL   float64 `json:"realized_pl"`
	UnrealizedPL float64 `json:"unrealized_pl"`
	FilledOrders int     `json:"filled_orders"`
}

const leaderboardSize = 50

func round2(x float64) float64 { return math.Round(x*100) / 100 }

// markPrice values shares of a symbol: the best bid (what they could be sold
// for now), else the last trade, else the holder's own average cost.
func markPrice(ex *engine.Exchange, symbol string, averageCost float64) float64 {
	if ob := ex.GetOrderBook(symbol); ob != nil {
		if bids, _ := ob.Snapshot(); len(bids) > 0 {
			return float64(bids[0].Price)
		}
	}
	if p, ok := ex.LastPrice(symbol); ok {
		return float64(p)
	}
	return averageCost
}

// buildLeaderboard ranks traders by total P&L, best first, and keeps the top
// leaderboardSize. Ties go to the trader with more filled orders.
func buildLeaderboard(traders []services.TraderAccount, price func(symbol string, averageCost float64) float64) []LeaderboardEntry {
	entries := make([]LeaderboardEntry, 0, len(traders))
	for _, t := range traders {
		var positions, cost float64
		for symbol, qty := range t.Holdings {
			avg := t.AverageCost[symbol]
			positions += float64(qty) * price(symbol, avg)
			cost += float64(qty) * avg
		}
		equity := t.Cash + t.ReservedCash + positions
		total := equity - services.StartingBalance
		entries = append(entries, LeaderboardEntry{
			Username:     t.Username,
			Equity:       round2(equity),
			TotalPL:      round2(total),
			ReturnPct:    round2(total / services.StartingBalance * 100),
			RealizedPL:   round2(t.RealizedPL),
			UnrealizedPL: round2(positions - cost),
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
		entries := buildLeaderboard(traders, func(symbol string, avg float64) float64 {
			return markPrice(ex, symbol, avg)
		})
		c.JSON(http.StatusOK, gin.H{
			"starting_balance": services.StartingBalance,
			"traders":          entries,
		})
	}
}
