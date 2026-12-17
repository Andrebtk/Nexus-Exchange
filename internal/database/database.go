package database

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/lib/pq"
)

var DB *sql.DB

func InitDB() (*sql.DB, error) {
	// Get database connection string from environment variable
	// Default to local PostgreSQL if not set
	dbConnStr := os.Getenv("DATABASE_URL")
	if dbConnStr == "" {
		dbConnStr = "postgres://postgres:postgres@localhost:5432/nexus?sslmode=disable"
	}

	var err error
	DB, err = sql.Open("postgres", dbConnStr)
	if err != nil {
		return nil, fmt.Errorf("failed to open database connection: %v", err)
	}

	// Keep the pool small: hosted Postgres (e.g. Supabase's free plan) caps
	// connections, and unbounded pools fail under load once the cap is hit.
	DB.SetMaxOpenConns(10)
	DB.SetMaxIdleConns(5)
	DB.SetConnMaxIdleTime(5 * time.Minute)

	// Test the database connection
	err = DB.Ping()
	if err != nil {
		return nil, fmt.Errorf("failed to ping database: %v", err)
	}

	log.Println("Successfully connected to PostgreSQL database")

	// Create tables if they don't exist
	err = createTables()
	if err != nil {
		return nil, fmt.Errorf("failed to create tables: %v", err)
	}

	return DB, nil
}

func createTables() error {
	statements := []struct {
		name string
		sql  string
	}{
		{"users table", `
		CREATE TABLE IF NOT EXISTS users (
			id SERIAL PRIMARY KEY,
			username VARCHAR(50) UNIQUE NOT NULL,
			email VARCHAR(100) UNIQUE NOT NULL,
			password_hash VARCHAR(255) NOT NULL,
			balance DECIMAL(15, 2) DEFAULT 0.00,
			profit DECIMAL(15, 2) DEFAULT 0.00,
			loss DECIMAL(15, 2) DEFAULT 0.00,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`},
		// quantity is the original order size; filled_quantity is how much has traded.
		{"orders table", `
		CREATE TABLE IF NOT EXISTS orders (
			id SERIAL PRIMARY KEY,
			user_id INTEGER REFERENCES users(id),
			symbol VARCHAR(10) NOT NULL,
			order_type VARCHAR(4) NOT NULL,
			quantity INTEGER NOT NULL,
			filled_quantity INTEGER NOT NULL DEFAULT 0,
			price DECIMAL(10, 2) NOT NULL,
			status VARCHAR(20) NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`},
		{"orders index", `CREATE INDEX IF NOT EXISTS idx_orders_user_status ON orders (user_id, status)`},
		{"active orders index", `CREATE INDEX IF NOT EXISTS idx_orders_status ON orders (status)`},
		{"transactions table", `
		CREATE TABLE IF NOT EXISTS transactions (
			id SERIAL PRIMARY KEY,
			user_id INTEGER REFERENCES users(id),
			order_id VARCHAR(50),
			amount DECIMAL(15, 2) NOT NULL,
			type VARCHAR(20) NOT NULL,
			timestamp TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`},
		{"cost_basis table", `
		CREATE TABLE IF NOT EXISTS cost_basis (
			user_id INTEGER NOT NULL,
			symbol VARCHAR(10) NOT NULL,
			quantity INTEGER NOT NULL DEFAULT 0,
			total_cost DECIMAL(15, 2) NOT NULL DEFAULT 0,
			PRIMARY KEY (user_id, symbol)
		)`},
		{"trades table", `
		CREATE TABLE IF NOT EXISTS trades (
			id BIGSERIAL PRIMARY KEY,
			symbol VARCHAR(10) NOT NULL,
			price BIGINT NOT NULL,
			quantity INTEGER NOT NULL,
			taker_side VARCHAR(4) NOT NULL,
			involves_user BOOLEAN NOT NULL DEFAULT false,
			executed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`},
		// Added after the trades table first shipped; a no-op on new databases.
		{"trades user flag", `ALTER TABLE trades ADD COLUMN IF NOT EXISTS involves_user BOOLEAN NOT NULL DEFAULT false`},
		{"trades index", `CREATE INDEX IF NOT EXISTS idx_trades_executed_at ON trades (executed_at)`},
	}

	// Databases created before filled_quantity existed need the column added
	// (before the index statements run against the orders table).
	migrated, err := migrateFilledQuantity()
	if err != nil {
		return err
	}

	for _, st := range statements {
		if _, err := DB.Exec(st.sql); err != nil {
			return fmt.Errorf("failed to create %s: %v", st.name, err)
		}
	}

	if migrated {
		if err := backfillCostBasis(); err != nil {
			return err
		}
	}

	if err := disableLegacySystemBotLogin(); err != nil {
		return err
	}

	log.Println("Database schema created/verified")
	return nil
}

// migrateFilledQuantity adds orders.filled_quantity to databases created
// before it existed. Older code tracked fills by overwriting quantity, so the
// best available backfill is: completed orders were fully filled, and the
// quantity of active/cancelled orders is what was still unfilled.
func migrateFilledQuantity() (bool, error) {
	var ordersExists, columnExists bool
	err := DB.QueryRow(`
		SELECT
			EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'orders'),
			EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'orders' AND column_name = 'filled_quantity')`,
	).Scan(&ordersExists, &columnExists)
	if err != nil {
		return false, fmt.Errorf("failed to inspect orders table: %v", err)
	}
	if !ordersExists || columnExists {
		return false, nil
	}

	tx, err := DB.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`ALTER TABLE orders ADD COLUMN filled_quantity INTEGER NOT NULL DEFAULT 0`); err != nil {
		return false, fmt.Errorf("failed to add filled_quantity: %v", err)
	}
	if _, err := tx.Exec(`UPDATE orders SET filled_quantity = quantity WHERE status = 'completed'`); err != nil {
		return false, fmt.Errorf("failed to backfill filled_quantity: %v", err)
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	log.Println("Migrated orders table: added filled_quantity")
	return true, nil
}

// backfillCostBasis runs once, right after the filled_quantity migration.
// Older code tracked holdings in a broken JSON column, so users who traded
// before cost_basis existed may have no row there. Give them one from their
// filled orders (net shares at their average buy price). Users who already
// have a cost_basis row are left alone.
func backfillCostBasis() error {
	res, err := DB.Exec(`
		INSERT INTO cost_basis (user_id, symbol, quantity, total_cost)
		SELECT user_id, symbol, net, net * avg_buy
		FROM (
			SELECT user_id, symbol,
				SUM(CASE WHEN order_type = 'BUY' THEN filled_quantity ELSE -filled_quantity END) AS net,
				COALESCE(SUM(CASE WHEN order_type = 'BUY' THEN filled_quantity * price END)
					/ NULLIF(SUM(CASE WHEN order_type = 'BUY' THEN filled_quantity END), 0), 0) AS avg_buy
			FROM orders
			WHERE filled_quantity > 0 AND user_id IS NOT NULL
			GROUP BY user_id, symbol
		) positions
		WHERE net > 0
		ON CONFLICT (user_id, symbol) DO NOTHING`)
	if err != nil {
		return fmt.Errorf("failed to backfill cost_basis: %v", err)
	}
	n, _ := res.RowsAffected()
	log.Printf("Backfilled %d holdings into cost_basis", n)
	return nil
}

// disableLegacySystemBotLogin locks the "system_bot" account that older
// versions created in Postgres with a hardcoded password. The market-maker bot
// lives in memory and never used it, but anyone could log into it.
func disableLegacySystemBotLogin() error {
	_, err := DB.Exec(`UPDATE users SET password_hash = '!' WHERE email = 'system@nexus.com' AND password_hash <> '!'`)
	if err != nil {
		return fmt.Errorf("failed to disable legacy system bot login: %v", err)
	}
	return nil
}

func CloseDB() {
	if DB != nil {
		DB.Close()
		log.Println("Database connection closed")
	}
}
