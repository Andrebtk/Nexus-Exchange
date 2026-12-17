package services

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"
)

// FillSide is one side of a fill. UserID 0 is the market-maker bot, whose
// cash lives in memory and which has no orders in the database.
type FillSide struct {
	UserID     int
	OrderID    int   // database order ID; 0 for the bot
	LimitPrice int64 // the order's limit price in cents; buy orders reserved cash at this price
}

// Fill is one match between a buyer and a seller, at the resting order's price.
type Fill struct {
	// Key identifies the fill for idempotency: unique to the server process
	// that matched it (see engine.NewExchange), so two copies of the server
	// running side by side during a deploy can never produce the same key,
	// while a retry of the same fill reuses it.
	Key        string
	Symbol     string
	Price      int64 // cents per share
	Quantity   int
	TakerSide  string // "buy" or "sell"
	ExecutedAt time.Time
	Buyer      FillSide
	Seller     FillSide
}

// SettlementService writes fills to the database.
type SettlementService struct {
	db *sql.DB
}

func NewSettlementService(db *sql.DB) *SettlementService {
	return &SettlementService{db: db}
}

// SettleFill applies a fill in one database transaction: the trade record,
// both orders' filled quantities, both users' holdings and realized P&L, and
// one ledger journal for the cash. Either all of it is saved or none of it
// is, so a crash can never leave a fill half-applied.
//
// It is idempotent: a fill whose key is already recorded is skipped, so
// retrying after an uncertain commit cannot apply it twice.
func (s *SettlementService) SettleFill(f Fill) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// The database numbers the trade; the fill key detects a repeat.
	var tradeID int64
	err = tx.QueryRow(`
		INSERT INTO trades (fill_key, symbol, price_cents, quantity, taker_side, involves_user, executed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (fill_key) DO NOTHING
		RETURNING id`,
		f.Key, f.Symbol, f.Price, f.Quantity, f.TakerSide, f.Buyer.UserID != 0 || f.Seller.UserID != 0, f.ExecutedAt).Scan(&tradeID)
	if errors.Is(err, sql.ErrNoRows) {
		log.Printf("WARNING: fill %s is already recorded; not settling it again", f.Key)
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to record trade: %v", err)
	}

	// Lock order rows before user rows, the same order cancellation uses, so
	// the two can never deadlock.
	for _, side := range []FillSide{f.Buyer, f.Seller} {
		if side.OrderID > 0 {
			if err := recordFill(tx, side.OrderID, f.Quantity); err != nil {
				return err
			}
		}
	}

	amount := int64(f.Quantity) * f.Price
	var entries []Entry

	if f.Buyer.UserID == 0 {
		entries = append(entries, Entry{AccountBot, 0, -amount})
	} else {
		// The buy order reserved its full limit price; at a better price the
		// difference goes back to the buyer's cash.
		reserved := int64(f.Quantity) * f.Buyer.LimitPrice
		entries = append(entries,
			Entry{AccountReserved, f.Buyer.UserID, -reserved},
			Entry{AccountCash, f.Buyer.UserID, reserved - amount})
		if err := addShares(tx, f.Buyer.UserID, f.Symbol, f.Quantity, amount); err != nil {
			return err
		}
	}

	if f.Seller.UserID == 0 {
		entries = append(entries, Entry{AccountBot, 0, amount})
	} else {
		entries = append(entries, Entry{AccountCash, f.Seller.UserID, amount})
		realized, err := removeShares(tx, f.Seller.UserID, f.Symbol, f.Quantity, amount)
		if err != nil {
			return err
		}
		if err := addRealizedPL(tx, f.Seller.UserID, realized); err != nil {
			return err
		}
	}

	// Trades between two bots move no money in the database.
	if f.Buyer.UserID != 0 || f.Seller.UserID != 0 {
		if err := postJournal(tx, "trade", fmt.Sprintf("trade:%d", tradeID), entries...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// recordFill adds a fill to an order and marks it completed once fully filled.
// A cancelled order stays cancelled: a fill matched just before the cancel
// can still be settled after it.
func recordFill(tx *sql.Tx, orderID, quantity int) error {
	_, err := tx.Exec(`
		UPDATE orders
		SET filled_quantity = filled_quantity + $1,
		    status = CASE WHEN status = 'active' AND filled_quantity + $1 >= quantity THEN 'completed' ELSE status END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $2`,
		quantity, orderID)
	if err != nil {
		return fmt.Errorf("failed to record fill on order %d: %v", orderID, err)
	}
	return nil
}

// addShares adds bought shares, and what they cost, to the user's position.
func addShares(tx *sql.Tx, userID int, symbol string, quantity int, cost int64) error {
	_, err := tx.Exec(`
		INSERT INTO cost_basis (user_id, symbol, quantity, total_cost_cents)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id, symbol) DO UPDATE
		SET quantity = cost_basis.quantity + EXCLUDED.quantity,
		    total_cost_cents = cost_basis.total_cost_cents + EXCLUDED.total_cost_cents`,
		userID, symbol, quantity, cost)
	if err != nil {
		return fmt.Errorf("failed to add %d %s to user %d: %v", quantity, symbol, userID, err)
	}
	return nil
}

// removeShares takes sold shares out of the user's position at their average
// cost and returns the realized P&L (proceeds minus that cost). The cost
// removed is rounded to the cent, and selling the whole position removes its
// whole cost, so no rounding error is left behind.
func removeShares(tx *sql.Tx, userID int, symbol string, quantity int, proceeds int64) (int64, error) {
	var held int
	var totalCost int64
	err := tx.QueryRow(`SELECT quantity, total_cost_cents FROM cost_basis WHERE user_id = $1 AND symbol = $2 FOR UPDATE`,
		userID, symbol).Scan(&held, &totalCost)
	if err == sql.ErrNoRows || (err == nil && held <= 0) {
		// Sell orders are checked against holdings when placed, so this only
		// happens with data from older versions; there is no cost to net against.
		log.Printf("WARNING: user %d sold %d %s with no position on record", userID, quantity, symbol)
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("failed to read %s position of user %d: %v", symbol, userID, err)
	}

	sold := min(quantity, held)
	removedCost := totalCost
	if sold < held {
		removedCost = (totalCost*int64(sold) + int64(held)/2) / int64(held)
	}
	if _, err := tx.Exec(`UPDATE cost_basis SET quantity = $1, total_cost_cents = $2 WHERE user_id = $3 AND symbol = $4`,
		held-sold, totalCost-removedCost, userID, symbol); err != nil {
		return 0, fmt.Errorf("failed to update %s position of user %d: %v", symbol, userID, err)
	}
	return proceeds - removedCost, nil
}

// addRealizedPL adds a gain to the user's profit or a loss (negative) to their loss.
func addRealizedPL(tx *sql.Tx, userID int, realized int64) error {
	var err error
	switch {
	case realized > 0:
		_, err = tx.Exec(`UPDATE users SET profit_cents = profit_cents + $1 WHERE id = $2`, realized, userID)
	case realized < 0:
		_, err = tx.Exec(`UPDATE users SET loss_cents = loss_cents + $1 WHERE id = $2`, realized, userID)
	}
	if err != nil {
		return fmt.Errorf("failed to update realized P&L of user %d: %v", userID, err)
	}
	return nil
}
