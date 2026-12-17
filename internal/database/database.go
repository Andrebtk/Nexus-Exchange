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
			balance_cents BIGINT NOT NULL DEFAULT 0 CONSTRAINT users_balance_cents_nonnegative CHECK (balance_cents >= 0),
			profit_cents BIGINT NOT NULL DEFAULT 0,
			loss_cents BIGINT NOT NULL DEFAULT 0,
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
			price_cents BIGINT NOT NULL,
			status VARCHAR(20) NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`},
		{"orders index", `CREATE INDEX IF NOT EXISTS idx_orders_user_status ON orders (user_id, status)`},
		{"active orders index", `CREATE INDEX IF NOT EXISTS idx_orders_status ON orders (status)`},
		{"cost_basis table", `
		CREATE TABLE IF NOT EXISTS cost_basis (
			user_id INTEGER NOT NULL,
			symbol VARCHAR(10) NOT NULL,
			quantity INTEGER NOT NULL DEFAULT 0,
			total_cost_cents BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (user_id, symbol)
		)`},
		{"trades table", `
		CREATE TABLE IF NOT EXISTS trades (
			id BIGSERIAL PRIMARY KEY,
			symbol VARCHAR(10) NOT NULL,
			price_cents BIGINT NOT NULL,
			quantity INTEGER NOT NULL,
			taker_side VARCHAR(4) NOT NULL,
			involves_user BOOLEAN NOT NULL DEFAULT false,
			executed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`},
		// Added after the trades table first shipped; a no-op on new databases.
		{"trades user flag", `ALTER TABLE trades ADD COLUMN IF NOT EXISTS involves_user BOOLEAN NOT NULL DEFAULT false`},
		{"trades index", `CREATE INDEX IF NOT EXISTS idx_trades_executed_at ON trades (executed_at)`},
		// Settlement's idempotency key: one per fill, unique to the server
		// process that matched it. Older rows have none.
		{"trades fill key", `ALTER TABLE trades ADD COLUMN IF NOT EXISTS fill_key VARCHAR(40)`},
		{"trades fill key index", `CREATE UNIQUE INDEX IF NOT EXISTS idx_trades_fill_key ON trades (fill_key)`},
		// Trades were briefly numbered by the server rather than the database;
		// move the ID sequence past them so new IDs never clash.
		{"trades id sequence", `
		DO $$
		DECLARE
			seq regclass := pg_get_serial_sequence('trades', 'id')::regclass;
			top bigint := (SELECT COALESCE(MAX(id), 0) FROM trades);
		BEGIN
			IF top > COALESCE(pg_sequence_last_value(seq), 0) THEN
				PERFORM setval(seq, top);
			END IF;
		END $$`},
		// Double-entry ledger: every money movement is a journal whose entries
		// sum to zero. "cash" and "reserved" belong to a user; "bot" (the
		// market-maker) and "funding" (where starting balances come from) don't.
		{"ledger journals table", `
		CREATE TABLE IF NOT EXISTS ledger_journals (
			id BIGSERIAL PRIMARY KEY,
			kind VARCHAR(20) NOT NULL,
			reference VARCHAR(50) NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`},
		{"ledger entries table", `
		CREATE TABLE IF NOT EXISTS ledger_entries (
			id BIGSERIAL PRIMARY KEY,
			journal_id BIGINT NOT NULL REFERENCES ledger_journals(id),
			account VARCHAR(10) NOT NULL CHECK (account IN ('cash', 'reserved', 'bot', 'funding')),
			user_id INTEGER,
			amount_cents BIGINT NOT NULL CHECK (amount_cents <> 0),
			CHECK ((account IN ('cash', 'reserved')) = (user_id IS NOT NULL))
		)`},
		{"ledger entries user index", `CREATE INDEX IF NOT EXISTS idx_ledger_entries_user ON ledger_entries (user_id, account)`},
		{"ledger entries journal index", `CREATE INDEX IF NOT EXISTS idx_ledger_entries_journal ON ledger_entries (journal_id)`},
		// The database itself refuses an unbalanced journal: this check runs
		// when the transaction commits, after all of a journal's entries exist.
		{"ledger balance check", `
		CREATE OR REPLACE FUNCTION ledger_check_journal_balanced() RETURNS trigger AS $$
		BEGIN
			IF (SELECT SUM(amount_cents) FROM ledger_entries WHERE journal_id = NEW.journal_id) <> 0 THEN
				RAISE EXCEPTION 'ledger journal % does not balance', NEW.journal_id;
			END IF;
			RETURN NULL;
		END
		$$ LANGUAGE plpgsql`},
		{"ledger balance trigger", `
		DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'ledger_journal_balanced') THEN
				CREATE CONSTRAINT TRIGGER ledger_journal_balanced
					AFTER INSERT ON ledger_entries
					DEFERRABLE INITIALLY DEFERRED
					FOR EACH ROW EXECUTE FUNCTION ledger_check_journal_balanced();
			END IF;
		END $$`},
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

	if err := migrateToCents(); err != nil {
		return err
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
		INSERT INTO cost_basis (user_id, symbol, quantity, total_cost_cents)
		SELECT user_id, symbol, net, ROUND(net * avg_buy)
		FROM (
			SELECT user_id, symbol,
				SUM(CASE WHEN order_type = 'BUY' THEN filled_quantity ELSE -filled_quantity END) AS net,
				COALESCE(SUM(CASE WHEN order_type = 'BUY' THEN filled_quantity * price_cents END)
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

// migrateToCents converts databases from before money was stored as integer
// cents: DECIMAL dollar columns become BIGINT cent columns, the old
// single-entry transactions table is replaced by the ledger, and every user
// gets an opening ledger journal for the cash they hold, so the ledger
// reconciles from the start. It all happens in one transaction, and each step
// only runs if its old column is still there.
func migrateToCents() error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	hasColumn := func(table, column string) (bool, error) {
		var exists bool
		err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2)`, table, column).Scan(&exists)
		return exists, err
	}

	steps := []struct {
		table, oldColumn string
		sql              []string
	}{
		{"users", "balance", []string{
			`ALTER TABLE users ADD COLUMN balance_cents BIGINT NOT NULL DEFAULT 0,
				ADD COLUMN profit_cents BIGINT NOT NULL DEFAULT 0,
				ADD COLUMN loss_cents BIGINT NOT NULL DEFAULT 0`,
			`UPDATE users SET balance_cents = ROUND(COALESCE(balance, 0) * 100),
				profit_cents = ROUND(COALESCE(profit, 0) * 100),
				loss_cents = ROUND(COALESCE(loss, 0) * 100)`,
			`ALTER TABLE users DROP COLUMN balance, DROP COLUMN profit, DROP COLUMN loss`,
			// NOT VALID: enforced from now on without failing on any legacy row.
			`ALTER TABLE users ADD CONSTRAINT users_balance_cents_nonnegative CHECK (balance_cents >= 0) NOT VALID`,
		}},
		{"orders", "price", []string{
			`ALTER TABLE orders ADD COLUMN price_cents BIGINT`,
			`UPDATE orders SET price_cents = ROUND(price * 100)`,
			`ALTER TABLE orders ALTER COLUMN price_cents SET NOT NULL, DROP COLUMN price`,
		}},
		{"cost_basis", "total_cost", []string{
			`ALTER TABLE cost_basis ADD COLUMN total_cost_cents BIGINT NOT NULL DEFAULT 0`,
			`UPDATE cost_basis SET total_cost_cents = ROUND(total_cost * 100)`,
			`ALTER TABLE cost_basis DROP COLUMN total_cost`,
		}},
		{"trades", "price", []string{
			`ALTER TABLE trades RENAME COLUMN price TO price_cents`,
			`UPDATE trades SET price_cents = price_cents * 100`,
		}},
	}

	usersMigrated := false
	for _, step := range steps {
		old, err := hasColumn(step.table, step.oldColumn)
		if err != nil {
			return fmt.Errorf("failed to inspect %s: %v", step.table, err)
		}
		if !old {
			continue
		}
		for _, q := range step.sql {
			if _, err := tx.Exec(q); err != nil {
				return fmt.Errorf("failed to migrate %s to cents: %v", step.table, err)
			}
		}
		if step.table == "users" {
			usersMigrated = true
		}
		log.Printf("Migrated %s.%s to integer cents", step.table, step.oldColumn)
	}

	if usersMigrated {
		if _, err := tx.Exec(`DROP TABLE IF EXISTS transactions`); err != nil {
			return fmt.Errorf("failed to drop transactions table: %v", err)
		}
		// Opening balances: each user's cash, plus the cash held for their
		// open buy orders, comes from the funding account.
		res, err := tx.Exec(`
			WITH accounts AS (
				SELECT u.id, u.balance_cents AS cash,
				       COALESCE(SUM((o.quantity - o.filled_quantity) * o.price_cents)
				                FILTER (WHERE o.status = 'active' AND o.order_type = 'BUY'), 0) AS reserved
				FROM users u LEFT JOIN orders o ON o.user_id = u.id
				GROUP BY u.id
			), journals AS (
				INSERT INTO ledger_journals (kind, reference)
				SELECT 'opening', 'user:' || id FROM accounts WHERE cash <> 0 OR reserved <> 0
				RETURNING id, reference
			)
			INSERT INTO ledger_entries (journal_id, account, user_id, amount_cents)
			SELECT j.id, e.account, e.user_id, e.amount
			FROM journals j
			JOIN accounts a ON j.reference = 'user:' || a.id
			CROSS JOIN LATERAL (VALUES
				('cash', a.id, a.cash),
				('reserved', a.id, a.reserved),
				('funding', NULL::INTEGER, -(a.cash + a.reserved))
			) AS e(account, user_id, amount)
			WHERE e.amount <> 0`)
		if err != nil {
			return fmt.Errorf("failed to write opening balances: %v", err)
		}
		n, _ := res.RowsAffected()
		log.Printf("Wrote %d opening ledger entries", n)
	}

	return tx.Commit()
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
