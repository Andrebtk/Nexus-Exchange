package services

import (
	"database/sql"
	"errors"
	"fmt"
)

// Ledger accounts. A user's "cash" is their spendable balance and "reserved"
// is cash held for their open buy orders. "bot" is the market-maker bot, an
// outside counterparty, and "funding" is where starting balances come from.
const (
	AccountCash     = "cash"
	AccountReserved = "reserved"
	AccountBot      = "bot"
	AccountFunding  = "funding"
)

// Entry is one line of a journal: Amount cents into (positive) or out of
// (negative) an account. UserID is set for cash and reserved, zero otherwise.
type Entry struct {
	Account string
	UserID  int
	Amount  int64
}

// ErrUnbalanced is returned for a journal whose entries do not sum to zero.
var ErrUnbalanced = errors.New("ledger journal does not balance")

// postJournal records one money movement inside tx. Its entries must sum to
// zero (a database trigger checks this again at commit). Cash entries are
// also applied to users.balance_cents: this is the only code that changes a
// balance, so balances can always be rebuilt from, and checked against, the
// ledger.
func postJournal(tx *sql.Tx, kind, reference string, entries ...Entry) error {
	var sum int64
	for _, e := range entries {
		sum += e.Amount
	}
	if sum != 0 {
		return fmt.Errorf("%w: %s %s is off by %d cents", ErrUnbalanced, kind, reference, sum)
	}

	var journalID int64
	if err := tx.QueryRow(`INSERT INTO ledger_journals (kind, reference) VALUES ($1, $2) RETURNING id`,
		kind, reference).Scan(&journalID); err != nil {
		return fmt.Errorf("failed to create %s journal: %v", kind, err)
	}

	for _, e := range entries {
		if e.Amount == 0 {
			continue
		}
		var userID any // NULL for accounts that belong to no user
		if e.UserID != 0 {
			userID = e.UserID
		}
		if _, err := tx.Exec(`INSERT INTO ledger_entries (journal_id, account, user_id, amount_cents) VALUES ($1, $2, $3, $4)`,
			journalID, e.Account, userID, e.Amount); err != nil {
			return fmt.Errorf("failed to write %s ledger entry: %v", e.Account, err)
		}
		if e.Account != AccountCash {
			continue
		}
		res, err := tx.Exec(`UPDATE users SET balance_cents = balance_cents + $1, updated_at = CURRENT_TIMESTAMP WHERE id = $2`,
			e.Amount, e.UserID)
		if err != nil {
			return fmt.Errorf("failed to update balance of user %d: %v", e.UserID, err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("user %d not found", e.UserID)
		}
	}
	return nil
}

// LedgerService checks stored balances against the ledger.
type LedgerService struct {
	db *sql.DB
}

func NewLedgerService(db *sql.DB) *LedgerService {
	return &LedgerService{db: db}
}

// Reconcile returns every discrepancy between the ledger and the rest of the
// database; none means the books balance. It checks that every journal sums
// to zero, that each user's balance equals their ledger cash, and that their
// ledger reserved cash equals what their open buy orders still hold.
//
// Fills are settled shortly after they match, so run it while no settlement is
// pending (at startup, or from the settlement worker) for an exact answer.
func (l *LedgerService) Reconcile() ([]string, error) {
	var problems []string

	rows, err := l.db.Query(`SELECT journal_id, SUM(amount_cents) FROM ledger_entries GROUP BY journal_id HAVING SUM(amount_cents) <> 0`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, sum int64
		if err := rows.Scan(&id, &sum); err != nil {
			rows.Close()
			return nil, err
		}
		problems = append(problems, fmt.Sprintf("journal %d is off by %d cents", id, sum))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = l.db.Query(`
		WITH ledger AS (
			SELECT user_id,
			       COALESCE(SUM(amount_cents) FILTER (WHERE account = 'cash'), 0) AS cash,
			       COALESCE(SUM(amount_cents) FILTER (WHERE account = 'reserved'), 0) AS reserved
			FROM ledger_entries WHERE user_id IS NOT NULL GROUP BY user_id
		), open_buys AS (
			SELECT user_id, SUM((quantity - filled_quantity) * price_cents) AS reserved
			FROM orders WHERE status = 'active' AND order_type = 'BUY' GROUP BY user_id
		)
		SELECT u.id, u.balance_cents, COALESCE(l.cash, 0), COALESCE(o.reserved, 0), COALESCE(l.reserved, 0)
		FROM users u
		LEFT JOIN ledger l ON l.user_id = u.id
		LEFT JOIN open_buys o ON o.user_id = u.id
		WHERE u.balance_cents <> COALESCE(l.cash, 0) OR COALESCE(o.reserved, 0) <> COALESCE(l.reserved, 0)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var balance, ledgerCash, ordersReserved, ledgerReserved int64
		if err := rows.Scan(&id, &balance, &ledgerCash, &ordersReserved, &ledgerReserved); err != nil {
			return nil, err
		}
		if balance != ledgerCash {
			problems = append(problems, fmt.Sprintf("user %d: balance %s but ledger cash %s", id, FormatCents(balance), FormatCents(ledgerCash)))
		}
		if ordersReserved != ledgerReserved {
			problems = append(problems, fmt.Sprintf("user %d: open buy orders hold %s but ledger reserved %s", id, FormatCents(ordersReserved), FormatCents(ledgerReserved)))
		}
	}
	return problems, rows.Err()
}
