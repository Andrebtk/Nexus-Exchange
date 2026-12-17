package services

import "database/sql"

// StartingBalance is the simulated cash every new account starts with.
const StartingBalance = 1000.00

// LeaderboardService reads what is needed to rank users by P&L.
type LeaderboardService struct {
	db *sql.DB
}

func NewLeaderboardService(db *sql.DB) *LeaderboardService {
	return &LeaderboardService{db: db}
}

// TraderAccount is one user's cash, holdings and trading activity.
type TraderAccount struct {
	UserID       int
	Username     string
	Cash         float64        // spendable balance
	ReservedCash float64        // held for open buy orders
	RealizedPL   float64        // profit + loss on closed positions
	FilledOrders int            // orders with at least one fill
	Holdings     map[string]int // shares per symbol
	AverageCost  map[string]float64
}

// Traders returns every user who has had at least one order filled.
// The legacy system bot account is excluded.
func (s *LeaderboardService) Traders() ([]TraderAccount, error) {
	rows, err := s.db.Query(`
		SELECT u.id, u.username, u.balance, u.profit + u.loss,
		       COALESCE(SUM(CASE WHEN o.status = 'active' AND o.order_type = 'BUY'
		                         THEN (o.quantity - o.filled_quantity) * o.price END), 0),
		       COUNT(o.id) FILTER (WHERE o.filled_quantity > 0)
		FROM users u
		JOIN orders o ON o.user_id = u.id
		WHERE u.email <> 'system@nexus.com'
		GROUP BY u.id
		HAVING COUNT(o.id) FILTER (WHERE o.filled_quantity > 0) > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byID := map[int]*TraderAccount{}
	var traders []TraderAccount
	for rows.Next() {
		var t TraderAccount
		if err := rows.Scan(&t.UserID, &t.Username, &t.Cash, &t.RealizedPL, &t.ReservedCash, &t.FilledOrders); err != nil {
			return nil, err
		}
		t.Holdings = map[string]int{}
		t.AverageCost = map[string]float64{}
		traders = append(traders, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range traders {
		byID[traders[i].UserID] = &traders[i]
	}

	holdings, err := s.db.Query(`SELECT user_id, symbol, quantity, total_cost FROM cost_basis WHERE quantity > 0`)
	if err != nil {
		return nil, err
	}
	defer holdings.Close()
	for holdings.Next() {
		var userID, qty int
		var symbol string
		var totalCost float64
		if err := holdings.Scan(&userID, &symbol, &qty, &totalCost); err != nil {
			return nil, err
		}
		if t, ok := byID[userID]; ok {
			t.Holdings[symbol] = qty
			t.AverageCost[symbol] = totalCost / float64(qty)
		}
	}
	return traders, holdings.Err()
}
