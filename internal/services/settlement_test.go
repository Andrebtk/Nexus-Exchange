package services

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"Nexus/internal/database"
	"Nexus/internal/models"
)

// These tests need a PostgreSQL database they can write to, named by
// TEST_DATABASE_URL, for example:
//
//	createdb nexus_test
//	TEST_DATABASE_URL="postgres://localhost/nexus_test?sslmode=disable" go test ./internal/services/
//
// They are skipped when it is not set. Never point it at real data.
func testDB(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	t.Setenv("DATABASE_URL", url)
	db, err := database.InitDB()
	if err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	return db
}

// newUser registers a user with the starting balance.
func newUser(t *testing.T, db *sql.DB) int {
	t.Helper()
	name := fmt.Sprintf("t%d", time.Now().UnixNano())
	u, err := NewPostgresUserService(db).RegisterUser(models.UserRegistration{
		Username: name, Email: name + "@example.test", Password: "not-a-real-password",
	})
	if err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}
	return u.ID
}

func balance(t *testing.T, db *sql.DB, userID int) int64 {
	t.Helper()
	var b int64
	if err := db.QueryRow(`SELECT balance_cents FROM users WHERE id = $1`, userID).Scan(&b); err != nil {
		t.Fatal(err)
	}
	return b
}

var keySeq atomic.Int64

// newFillKey returns a fill key no other test run has used.
func newFillKey() string {
	return fmt.Sprintf("test-%d-%d", time.Now().UnixNano(), keySeq.Add(1))
}

func settle(t *testing.T, db *sql.DB, qty int, price int64, buyer, seller FillSide) Fill {
	t.Helper()
	f := Fill{
		Key: newFillKey(), Symbol: "TEST", Price: price, Quantity: qty,
		TakerSide: "buy", ExecutedAt: time.Now(), Buyer: buyer, Seller: seller,
	}
	if err := NewSettlementService(db).SettleFill(f); err != nil {
		t.Fatalf("SettleFill: %v", err)
	}
	return f
}

func assertReconciled(t *testing.T, db *sql.DB) {
	t.Helper()
	problems, err := NewLedgerService(db).Reconcile()
	if err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if len(problems) > 0 {
		t.Fatalf("ledger does not reconcile:\n%s", strings.Join(problems, "\n"))
	}
}

func filled(t *testing.T, db *sql.DB, orderID int) (int, string) {
	t.Helper()
	var n int
	var status string
	if err := db.QueryRow(`SELECT filled_quantity, status FROM orders WHERE id = $1`, orderID).Scan(&n, &status); err != nil {
		t.Fatal(err)
	}
	return n, status
}

func position(t *testing.T, db *sql.DB, userID int) (qty int, cost int64) {
	t.Helper()
	err := db.QueryRow(`SELECT quantity, total_cost_cents FROM cost_basis WHERE user_id = $1 AND symbol = 'TEST'`, userID).Scan(&qty, &cost)
	if err != nil && err != sql.ErrNoRows {
		t.Fatal(err)
	}
	return qty, cost
}

func wantCents(t *testing.T, what string, got, want int64) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %s, want %s", what, FormatCents(got), FormatCents(want))
	}
}

// A full cycle (buy from the bot below the limit price, sell to another user
// at a profit, cancel an open buy) leaves the expected balances, holdings and
// P&L, and a ledger that reconciles.
func TestTradingCycleReconciles(t *testing.T) {
	db := testDB(t)
	orders := NewOrderService(db)
	alice, bob := newUser(t, db), newUser(t, db)
	bot := FillSide{}

	// Bob buys 5 with a $101 limit; it fills at $100 against the bot.
	// $505 is reserved, $5 of it comes back.
	bobBuy, err := orders.PlaceBuyOrderAtomically(bob, "TEST", 5, 101_00)
	if err != nil {
		t.Fatal(err)
	}
	wantCents(t, "bob after placing", balance(t, db, bob), 495_00)
	settle(t, db, 5, 100_00, FillSide{bob, bobBuy.ID, 101_00}, bot)
	wantCents(t, "bob after buying", balance(t, db, bob), 500_00)
	if n, status := filled(t, db, bobBuy.ID); n != 5 || status != "completed" {
		t.Errorf("bob's buy: filled %d, %s; want 5, completed", n, status)
	}

	// Bob sells 2 at $120 to Alice, whose buy has a $125 limit.
	bobSell, err := orders.PlaceSellOrderAtomically(bob, "TEST", 2, 120_00)
	if err != nil {
		t.Fatal(err)
	}
	aliceBuy, err := orders.PlaceBuyOrderAtomically(alice, "TEST", 2, 125_00)
	if err != nil {
		t.Fatal(err)
	}
	settle(t, db, 2, 120_00, FillSide{alice, aliceBuy.ID, 125_00}, FillSide{bob, bobSell.ID, 120_00})
	wantCents(t, "alice after buying", balance(t, db, alice), 760_00)
	wantCents(t, "bob after selling", balance(t, db, bob), 740_00)

	// Bob's 2 shares cost $200 of his $500, so he realized $40.
	var profit, loss int64
	if err := db.QueryRow(`SELECT profit_cents, loss_cents FROM users WHERE id = $1`, bob).Scan(&profit, &loss); err != nil {
		t.Fatal(err)
	}
	wantCents(t, "bob's realized profit", profit, 40_00)
	if qty, cost := position(t, db, bob); qty != 3 || cost != 300_00 {
		t.Errorf("bob holds %d costing %s, want 3 costing $300.00", qty, FormatCents(cost))
	}

	// Alice places a $90 buy and cancels it: the reserved cash comes back.
	open, err := orders.PlaceBuyOrderAtomically(alice, "TEST", 1, 90_00)
	if err != nil {
		t.Fatal(err)
	}
	wantCents(t, "alice with an open order", balance(t, db, alice), 670_00)
	if err := orders.CancelOrder(open.ID, alice, 1); err != nil {
		t.Fatal(err)
	}
	wantCents(t, "alice after cancelling", balance(t, db, alice), 760_00)
	if err := orders.CancelOrder(open.ID, alice, 1); !errors.Is(err, ErrOrderNotActive) {
		t.Errorf("cancelling twice: got %v, want ErrOrderNotActive", err)
	}

	assertReconciled(t, db)
}

// Selling a position in parts removes its cost to the cent, with nothing
// left over from rounding.
func TestSellingWholePositionRemovesAllCost(t *testing.T) {
	db := testDB(t)
	orders := NewOrderService(db)
	carol := newUser(t, db)
	bot := FillSide{}

	// 1 share at $100.00 and 2 at $100.01: $300.02 for 3 shares.
	buy, err := orders.PlaceBuyOrderAtomically(carol, "TEST", 3, 100_01)
	if err != nil {
		t.Fatal(err)
	}
	settle(t, db, 1, 100_00, FillSide{carol, buy.ID, 100_01}, bot)
	settle(t, db, 2, 100_01, FillSide{carol, buy.ID, 100_01}, bot)

	sell, err := orders.PlaceSellOrderAtomically(carol, "TEST", 3, 50_00)
	if err != nil {
		t.Fatal(err)
	}
	settle(t, db, 1, 50_00, bot, FillSide{carol, sell.ID, 50_00})
	if qty, cost := position(t, db, carol); qty != 2 || cost != 200_01 {
		t.Errorf("after selling 1: %d costing %s, want 2 costing $200.01", qty, FormatCents(cost))
	}
	settle(t, db, 2, 50_00, bot, FillSide{carol, sell.ID, 50_00})
	if qty, cost := position(t, db, carol); qty != 0 || cost != 0 {
		t.Errorf("after selling all: %d costing %s, want nothing", qty, FormatCents(cost))
	}

	var loss int64
	if err := db.QueryRow(`SELECT loss_cents FROM users WHERE id = $1`, carol).Scan(&loss); err != nil {
		t.Fatal(err)
	}
	wantCents(t, "realized loss", loss, -(300_02 - 150_00))
	assertReconciled(t, db)
}

// Settling the same fill twice, as a retry after an uncertain commit would,
// applies it once.
func TestSettleFillIsIdempotent(t *testing.T) {
	db := testDB(t)
	dave := newUser(t, db)
	buy, err := NewOrderService(db).PlaceBuyOrderAtomically(dave, "TEST", 2, 100_00)
	if err != nil {
		t.Fatal(err)
	}
	f := settle(t, db, 1, 100_00, FillSide{dave, buy.ID, 100_00}, FillSide{})
	if err := NewSettlementService(db).SettleFill(f); err != nil {
		t.Fatalf("second SettleFill: %v", err)
	}
	if n, _ := filled(t, db, buy.ID); n != 1 {
		t.Errorf("filled %d after settling the same fill twice, want 1", n)
	}
	assertReconciled(t, db)
}

// Two server processes running side by side, as during a deploy, number
// their trades from the same point. Their fills must both be settled, not
// mistaken for repeats of each other.
func TestTwoServersSettlingAtOnce(t *testing.T) {
	db := testDB(t)
	orders := NewOrderService(db)
	gina, hugo := newUser(t, db), newUser(t, db)
	ginaBuy, err := orders.PlaceBuyOrderAtomically(gina, "TEST", 1, 100_00)
	if err != nil {
		t.Fatal(err)
	}
	hugoBuy, err := orders.PlaceBuyOrderAtomically(hugo, "TEST", 1, 100_00)
	if err != nil {
		t.Fatal(err)
	}

	run := fmt.Sprintf("%d", time.Now().UnixNano())
	settlement := NewSettlementService(db)
	for _, f := range []Fill{
		{Key: "old-" + run + ":1042", Buyer: FillSide{gina, ginaBuy.ID, 100_00}},
		{Key: "new-" + run + ":1042", Buyer: FillSide{hugo, hugoBuy.ID, 100_00}},
	} {
		f.Symbol, f.Price, f.Quantity, f.TakerSide, f.ExecutedAt = "TEST", 100_00, 1, "buy", time.Now()
		if err := settlement.SettleFill(f); err != nil {
			t.Fatalf("SettleFill %s: %v", f.Key, err)
		}
	}

	for _, id := range []int{ginaBuy.ID, hugoBuy.ID} {
		if n, status := filled(t, db, id); n != 1 || status != "completed" {
			t.Errorf("order %d: filled %d, %s; want 1, completed", id, n, status)
		}
	}
	assertReconciled(t, db)
}

// A fill that fails part way through saves nothing at all.
func TestFailedSettlementSavesNothing(t *testing.T) {
	db := testDB(t)
	erin := newUser(t, db)
	buy, err := NewOrderService(db).PlaceBuyOrderAtomically(erin, "TEST", 1, 100_00)
	if err != nil {
		t.Fatal(err)
	}

	// The seller does not exist, so the last step (crediting the seller's
	// cash) fails after the trade, the fill and Erin's shares were written.
	f := Fill{
		Key: newFillKey(), Symbol: "TEST", Price: 100_00, Quantity: 1, TakerSide: "buy",
		ExecutedAt: time.Now(), Buyer: FillSide{erin, buy.ID, 100_00}, Seller: FillSide{UserID: -1},
	}
	if err := NewSettlementService(db).SettleFill(f); err == nil {
		t.Fatal("SettleFill succeeded for a seller that does not exist")
	}

	var trades int
	if err := db.QueryRow(`SELECT COUNT(*) FROM trades WHERE fill_key = $1`, f.Key).Scan(&trades); err != nil {
		t.Fatal(err)
	}
	if n, status := filled(t, db, buy.ID); trades != 0 || n != 0 || status != "active" {
		t.Errorf("after a failed settlement: %d trades saved, order filled %d (%s); want none, 0 (active)", trades, n, status)
	}
	if qty, _ := position(t, db, erin); qty != 0 {
		t.Errorf("erin holds %d shares after a failed settlement, want 0", qty)
	}
	assertReconciled(t, db)
}

// The ledger refuses unbalanced journals, both in Go and in the database.
func TestUnbalancedJournalIsRejected(t *testing.T) {
	db := testDB(t)
	frank := newUser(t, db)

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	err = postJournal(tx, "test", "unbalanced", Entry{AccountCash, frank, 1_00})
	tx.Rollback()
	if !errors.Is(err, ErrUnbalanced) {
		t.Errorf("postJournal: got %v, want ErrUnbalanced", err)
	}

	// Bypass Go and write an unbalanced journal directly: the commit fails.
	tx, err = db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	var journal int64
	if err := tx.QueryRow(`INSERT INTO ledger_journals (kind, reference) VALUES ('test', 'raw') RETURNING id`).Scan(&journal); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO ledger_entries (journal_id, account, amount_cents) VALUES ($1, 'funding', 500)`, journal); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err == nil || !strings.Contains(err.Error(), "does not balance") {
		t.Errorf("commit of an unbalanced journal: got %v, want a 'does not balance' error", err)
	}
	assertReconciled(t, db)
}

func TestFormatCents(t *testing.T) {
	for c, want := range map[int64]string{0: "$0.00", 5: "$0.05", 123456: "$1234.56", -250: "-$2.50"} {
		if got := FormatCents(c); got != want {
			t.Errorf("FormatCents(%d) = %q, want %q", c, got, want)
		}
	}
}
