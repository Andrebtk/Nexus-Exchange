package services

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
)

type OrderService struct {
	db *sql.DB
}

func NewOrderService(db *sql.DB) *OrderService {
	return &OrderService{db: db}
}

// Order is a row of the orders table. Quantity is the original order size;
// FilledQuantity is how much of it has traded so far.
type Order struct {
	ID             int     `json:"id"`
	UserID         int     `json:"user_id"`
	Symbol         string  `json:"symbol"`
	OrderType      string  `json:"order_type"`
	Quantity       int     `json:"quantity"`
	FilledQuantity int     `json:"filled_quantity"`
	Price          float64 `json:"price"`
	Status         string  `json:"status"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

// Remaining returns the part of the order that has not traded yet.
func (o Order) Remaining() int {
	return o.Quantity - o.FilledQuantity
}

// ErrSelfTrade is returned when a new order would match one of the same
// user's own resting orders on the other side of the book.
var ErrSelfTrade = errors.New("this order would trade against one of your own open orders; cancel it first or change the price")

const orderColumns = `id, user_id, symbol, order_type, quantity, filled_quantity, price, status, created_at, updated_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanOrder(row rowScanner) (Order, error) {
	var o Order
	err := row.Scan(&o.ID, &o.UserID, &o.Symbol, &o.OrderType, &o.Quantity, &o.FilledQuantity,
		&o.Price, &o.Status, &o.CreatedAt, &o.UpdatedAt)
	return o, err
}

func (s *OrderService) queryOrders(query string, args ...any) ([]Order, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		log.Printf("Failed to query orders: %v", err)
		return nil, err
	}
	defer rows.Close()

	orders := []Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan order: %v", err)
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

// lockUser locks the user's row for the rest of tx, so order checks for the
// same user (balance, holdings, self-trade) cannot interleave.
func lockUser(tx *sql.Tx, userID int) (balance float64, err error) {
	err = tx.QueryRow("SELECT balance FROM users WHERE id = $1 FOR UPDATE", userID).Scan(&balance)
	if err != nil {
		return 0, fmt.Errorf("failed to lock user: %v", err)
	}
	return balance, nil
}

// wouldSelfTrade reports whether the user has a resting order on the opposite
// side that a new order at price would match against.
func wouldSelfTrade(tx *sql.Tx, userID int, symbol string, isBuy bool, price float64) (bool, error) {
	query := `SELECT EXISTS (SELECT 1 FROM orders WHERE user_id = $1 AND symbol = $2
		AND status = 'active' AND order_type = 'SELL' AND price <= $3)`
	if !isBuy {
		query = `SELECT EXISTS (SELECT 1 FROM orders WHERE user_id = $1 AND symbol = $2
		AND status = 'active' AND order_type = 'BUY' AND price >= $3)`
	}
	var exists bool
	if err := tx.QueryRow(query, userID, symbol, price).Scan(&exists); err != nil {
		return false, fmt.Errorf("failed to check own orders: %v", err)
	}
	return exists, nil
}

func insertOrder(tx *sql.Tx, userID int, symbol, orderType string, quantity int, price float64) (*Order, error) {
	row := tx.QueryRow(`
		INSERT INTO orders (user_id, symbol, order_type, quantity, price, status)
		VALUES ($1, $2, $3, $4, $5, 'active')
		RETURNING `+orderColumns,
		userID, symbol, orderType, quantity, price)
	o, err := scanOrder(row)
	if err != nil {
		return nil, fmt.Errorf("failed to insert order: %v", err)
	}
	return &o, nil
}

// PlaceBuyOrderAtomically checks and deducts the balance and creates the order in one transaction.
func (s *OrderService) PlaceBuyOrderAtomically(userID int, symbol string, quantity int, price float64) (*Order, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %v", err)
	}
	defer tx.Rollback()

	balance, err := lockUser(tx, userID)
	if err != nil {
		return nil, err
	}

	if self, err := wouldSelfTrade(tx, userID, symbol, true, price); err != nil {
		return nil, err
	} else if self {
		return nil, ErrSelfTrade
	}

	requiredBalance := float64(quantity) * price
	if balance < requiredBalance {
		return nil, fmt.Errorf("insufficient balance. Required: $%.2f, Available: $%.2f", requiredBalance, balance)
	}

	if _, err = tx.Exec("UPDATE users SET balance = balance - $1 WHERE id = $2", requiredBalance, userID); err != nil {
		return nil, fmt.Errorf("failed to deduct balance: %v", err)
	}

	order, err := insertOrder(tx, userID, symbol, "BUY", quantity, price)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %v", err)
	}
	return order, nil
}

// PlaceSellOrderAtomically checks the user has enough unreserved shares and creates the order in one transaction.
func (s *OrderService) PlaceSellOrderAtomically(userID int, symbol string, quantity int, price float64) (*Order, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %v", err)
	}
	defer tx.Rollback()

	if _, err := lockUser(tx, userID); err != nil {
		return nil, err
	}

	if self, err := wouldSelfTrade(tx, userID, symbol, false, price); err != nil {
		return nil, err
	} else if self {
		return nil, ErrSelfTrade
	}

	// Shares owned come from cost_basis, which settlement updates on every fill.
	var owned int
	err = tx.QueryRow(`SELECT COALESCE((SELECT quantity FROM cost_basis WHERE user_id = $1 AND symbol = $2), 0)`,
		userID, symbol).Scan(&owned)
	if err != nil {
		return nil, fmt.Errorf("failed to get holdings: %v", err)
	}

	reserved, err := activeSellRemaining(tx, userID, symbol)
	if err != nil {
		return nil, err
	}

	available := owned - reserved
	if quantity > available {
		return nil, fmt.Errorf("insufficient shares. Trying to sell %d %s, but only %d available (owned: %d, in open sell orders: %d)",
			quantity, symbol, available, owned, reserved)
	}

	order, err := insertOrder(tx, userID, symbol, "SELL", quantity, price)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %v", err)
	}
	return order, nil
}

type queryRower interface {
	QueryRow(query string, args ...any) *sql.Row
}

func activeSellRemaining(q queryRower, userID int, symbol string) (int, error) {
	var total int
	err := q.QueryRow(`
		SELECT COALESCE(SUM(quantity - filled_quantity), 0)
		FROM orders
		WHERE user_id = $1 AND symbol = $2 AND order_type = 'SELL' AND status = 'active'`,
		userID, symbol,
	).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("failed to get reserved shares: %v", err)
	}
	return total, nil
}

// GetActiveSellQuantity returns the unfilled shares in the user's open sell orders for a symbol.
func (s *OrderService) GetActiveSellQuantity(userID int, symbol string) (int, error) {
	return activeSellRemaining(s.db, userID, symbol)
}

func (s *OrderService) GetActiveOrders(userID int) ([]Order, error) {
	return s.queryOrders(`SELECT `+orderColumns+` FROM orders
		WHERE user_id = $1 AND status = 'active'
		ORDER BY created_at DESC`, userID)
}

// GetAllActiveOrders returns every open order, oldest first, to rebuild the book on startup.
func (s *OrderService) GetAllActiveOrders() ([]Order, error) {
	return s.queryOrders(`SELECT ` + orderColumns + ` FROM orders
		WHERE status = 'active'
		ORDER BY created_at ASC, id ASC`)
}

func (s *OrderService) GetOrderHistory(userID int) ([]Order, error) {
	return s.queryOrders(`SELECT `+orderColumns+` FROM orders
		WHERE user_id = $1 AND status IN ('completed', 'cancelled')
		ORDER BY updated_at DESC
		LIMIT 50`, userID)
}

func (s *OrderService) GetOrderByID(orderID int) (*Order, error) {
	o, err := scanOrder(s.db.QueryRow(`SELECT `+orderColumns+` FROM orders WHERE id = $1`, orderID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("order not found")
		}
		log.Printf("Failed to fetch order %d: %v", orderID, err)
		return nil, err
	}
	return &o, nil
}

// RecordFill adds a fill to an order and marks it completed once fully filled.
func (s *OrderService) RecordFill(orderID int, quantity int) error {
	_, err := s.db.Exec(`
		UPDATE orders
		SET filled_quantity = filled_quantity + $1,
		    status = CASE WHEN status = 'active' AND filled_quantity + $1 >= quantity THEN 'completed' ELSE status END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $2`,
		quantity, orderID)
	if err != nil {
		log.Printf("Failed to record fill of %d on order %d: %v", quantity, orderID, err)
	}
	return err
}

// CancelOrder marks an order cancelled if it is still active.
func (s *OrderService) CancelOrder(orderID int) error {
	res, err := s.db.Exec(`
		UPDATE orders SET status = 'cancelled', updated_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND status = 'active'`, orderID)
	if err != nil {
		log.Printf("Failed to cancel order %d: %v", orderID, err)
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("order %d is no longer active", orderID)
	}
	return nil
}
