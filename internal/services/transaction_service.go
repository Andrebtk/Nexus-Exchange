package services

import (
	"database/sql"
	"log"
	"strconv"
	"time"
)

// TransactionService records trade cash flows in the transactions table.
type TransactionService struct {
	db *sql.DB
}

func NewPostgresTransactionService(db *sql.DB) *TransactionService {
	return &TransactionService{db: db}
}

// RecordTransaction persists a cash flow for a real (numeric) user. The
// in-memory market-maker bot is not a database user and is skipped.
func (ts *TransactionService) RecordTransaction(userID, orderID, transactionType string, amount float64) {
	if ts == nil || ts.db == nil {
		return
	}
	numericUserID, err := strconv.Atoi(userID)
	if err != nil {
		return
	}
	_, err = ts.db.Exec(`
		INSERT INTO transactions (user_id, order_id, amount, type, timestamp)
		VALUES ($1, $2, $3, $4, $5)`,
		numericUserID, orderID, amount, transactionType, time.Now())
	if err != nil {
		log.Printf("Warning: Failed to persist transaction for user %s: %v", userID, err)
	}
}
