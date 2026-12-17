package services

import (
	"database/sql"
	"time"
)

// TradeService saves executed trades so the trade tape and price chart
// survive restarts.
type TradeService struct {
	db *sql.DB
}

func NewTradeService(db *sql.DB) *TradeService {
	return &TradeService{db: db}
}

// StoredTrade is a trade as read back from the database.
type StoredTrade struct {
	ID         int64
	Symbol     string
	Price      uint64
	Quantity   int
	TakerSide  string
	User       bool
	ExecutedAt time.Time
}

// RecordTrade saves one trade.
// user is true when a real user, not a bot, was on either side.
func (s *TradeService) RecordTrade(symbol string, price uint64, quantity int, takerSide string, user bool, at time.Time) error {
	_, err := s.db.Exec(
		`INSERT INTO trades (symbol, price, quantity, taker_side, involves_user, executed_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		symbol, price, quantity, takerSide, user, at,
	)
	return err
}

// TradesSince returns every trade executed after since, oldest first.
func (s *TradeService) TradesSince(since time.Time) ([]StoredTrade, error) {
	rows, err := s.db.Query(
		`SELECT id, symbol, price, quantity, taker_side, involves_user, executed_at
		 FROM trades WHERE executed_at > $1 ORDER BY id`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var trades []StoredTrade
	for rows.Next() {
		var t StoredTrade
		if err := rows.Scan(&t.ID, &t.Symbol, &t.Price, &t.Quantity, &t.TakerSide, &t.User, &t.ExecutedAt); err != nil {
			return nil, err
		}
		trades = append(trades, t)
	}
	return trades, rows.Err()
}

// DeleteTradesBefore removes trades older than before and returns how many
// were deleted. It keeps the table from growing without limit.
func (s *TradeService) DeleteTradesBefore(before time.Time) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM trades WHERE executed_at < $1`, before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
