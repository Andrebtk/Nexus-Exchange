package engine

import (
	"Nexus/internal/services"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// SettlementJob is one fill to settle in the database: the maker and taker
// each traded MatchedQuantity shares at Price (the maker's price).
type SettlementJob struct {
	MakerOrder      Order
	TakerOrder      Order
	MatchedQuantity int
	Price           uint64
	Trade           Trade
}

// botStartingBalance is the market-maker bot's in-memory cash, in cents.
const botStartingBalance = 1_000_000_000

// BotUserID identifies orders placed by the in-memory market-maker bots.
const BotUserID = "system_bot"

// botWallet holds the market-maker bot's cash in cents. Bots on different
// symbols run in parallel and settlement runs on its own goroutine, so access
// is locked.
type botWallet struct {
	mu      sync.Mutex
	balance int64
}

func (w *botWallet) canAfford(amount int64) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.balance >= amount
}

func (w *botWallet) add(amount int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.balance += amount
}

// Exchange routes orders to one order book per symbol. Each book has its own
// lock, so orders on different symbols are matched in parallel; e.mu only
// guards the books and tapes maps themselves.
type Exchange struct {
	books map[string]*OrderBook
	tapes map[string]*tradeTape // recent trades per symbol
	mu    sync.RWMutex

	tradeSeq   atomic.Int64 // last trade ID handed out
	instanceID string       // random per process; prefixes fill keys

	bot botWallet

	settlement     *services.SettlementService
	settlementChan chan SettlementJob
	whenSettled    chan func()
}

// NewExchange creates an exchange that settles fills with settlement. It may
// be nil (as in tests and benchmarks), in which case nothing is saved.
func NewExchange(settlement *services.SettlementService) *Exchange {
	ex := &Exchange{
		books:          make(map[string]*OrderBook),
		tapes:          make(map[string]*tradeTape),
		bot:            botWallet{balance: botStartingBalance},
		settlement:     settlement,
		settlementChan: make(chan SettlementJob, 10000), // buffer for bursts of fills
		whenSettled:    make(chan func()),
		instanceID:     newInstanceID(),
	}

	go ex.runSettlementWorker()
	return ex
}

// newInstanceID returns a random ID for this server process. During a deploy
// two processes run side by side; their fill keys must never collide.
func newInstanceID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	return hex.EncodeToString(b)
}

// SetLastTradeID makes new trade IDs continue after id, the highest one
// already saved, so the trade tape keeps counting up after a restart. Call it
// before any order is routed.
func (e *Exchange) SetLastTradeID(id int64) {
	if id > e.tradeSeq.Load() {
		e.tradeSeq.Store(id)
	}
}

// WhenSettled runs fn on the settlement worker once every fill queued so far
// has been settled, and waits for it to finish. Use it for checks that need
// the database to be in step with the matching engine.
func (e *Exchange) WhenSettled(fn func()) {
	done := make(chan struct{})
	e.whenSettled <- func() {
		defer close(done)
		fn()
	}
	<-done
}

// runSettlementWorker settles fills one at a time, in the order they matched.
func (e *Exchange) runSettlementWorker() {
	for {
		select {
		case job := <-e.settlementChan:
			e.processSettlementJob(job)
		case fn := <-e.whenSettled:
			for len(e.settlementChan) > 0 {
				e.processSettlementJob(<-e.settlementChan)
			}
			fn()
		}
	}
}

func (e *Exchange) getOrCreateBook(symbol string) *OrderBook {
	e.mu.RLock()
	book, ok := e.books[symbol]
	e.mu.RUnlock()
	if ok {
		return book
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if book, ok = e.books[symbol]; !ok {
		book = NewOrderBook()
		e.books[symbol] = book
		e.tapes[symbol] = &tradeTape{}
	}
	return book
}

// RouteOrder matches o in its symbol's book and queues the fills for settlement.
func (e *Exchange) RouteOrder(o *Order) {
	if o.UserID == BotUserID {
		if o.IsBuy && !e.bot.canAfford(int64(o.Quantity)*int64(o.Price)) {
			log.Printf("WARNING: Bot order %s rejected: insufficient bot balance", o.Id)
			return
		}
	} else if _, err := strconv.Atoi(o.UserID); err != nil {
		// Real users' balances and shares are checked and reserved by the API
		// before the order reaches the engine.
		log.Printf("ERROR: Order %s rejected: invalid user ID %q", o.Id, o.UserID)
		return
	}

	book := e.getOrCreateBook(o.Symbol)
	tape := e.getTape(o.Symbol)

	side := "sell"
	if o.IsBuy {
		side = "buy"
	}

	// Record trades and queue fills while still holding the book lock, so both
	// are in the order the fills happened. Copies are taken here because the
	// next order on this book may modify the maker.
	book.mu.Lock()
	defer book.mu.Unlock()
	for _, fill := range book.processLocked(o) {
		trade := Trade{
			ID:       e.tradeSeq.Add(1),
			Symbol:   o.Symbol,
			Price:    fill.Price,
			Quantity: fill.Quantity,
			Side:     side,
			User:     o.UserID != BotUserID || fill.MakerOrder.UserID != BotUserID,
			Time:     time.Now(),
		}
		tape.add(trade)
		e.settlementChan <- SettlementJob{
			MakerOrder:      *fill.MakerOrder,
			TakerOrder:      *o,
			MatchedQuantity: fill.Quantity,
			Price:           fill.Price,
			Trade:           trade,
		}
	}
}

// settleAttempts is how many times a fill is tried against the database
// before giving up on it.
const settleAttempts = 5

func (e *Exchange) processSettlementJob(job SettlementJob) {
	buyer, seller := job.MakerOrder, job.TakerOrder
	if job.TakerOrder.IsBuy {
		buyer, seller = job.TakerOrder, job.MakerOrder
	}
	amount := int64(job.MatchedQuantity) * int64(job.Price)

	// The bot's cash lives in memory; nothing was reserved when it ordered.
	if buyer.UserID == BotUserID {
		e.bot.add(-amount)
	}
	if seller.UserID == BotUserID {
		e.bot.add(amount)
	}

	if e.settlement == nil {
		return
	}
	fill := services.Fill{
		Key:        fmt.Sprintf("%s:%d", e.instanceID, job.Trade.ID),
		Symbol:     job.Trade.Symbol,
		Price:      int64(job.Price),
		Quantity:   job.MatchedQuantity,
		TakerSide:  job.Trade.Side,
		ExecutedAt: job.Trade.Time,
		Buyer:      fillSide(buyer),
		Seller:     fillSide(seller),
	}

	// Settlement is idempotent, so retrying after an error is safe even if the
	// failed attempt did commit.
	for attempt := 1; ; attempt++ {
		err := e.settlement.SettleFill(fill)
		if err == nil {
			return
		}
		if attempt == settleAttempts {
			// Nothing of this fill was saved. The database stays consistent; the
			// in-memory book is rebuilt from it on the next restart.
			log.Printf("ERROR: Giving up on settling fill %s after %d attempts: %v", fill.Key, attempt, err)
			return
		}
		log.Printf("WARNING: Settling fill %s failed (attempt %d), retrying: %v", fill.Key, attempt, err)
		time.Sleep(time.Duration(attempt) * 200 * time.Millisecond)
	}
}

// fillSide describes one order's side of a fill for settlement. The bot has
// no user or order in the database. RouteOrder has already checked that
// every other user ID is numeric.
func fillSide(o Order) services.FillSide {
	if o.UserID == BotUserID {
		return services.FillSide{}
	}
	userID, _ := strconv.Atoi(o.UserID)
	return services.FillSide{UserID: userID, OrderID: o.DBOrderID, LimitPrice: int64(o.Price)}
}

// RestoreOrder puts a previously active order back into its book without
// matching or balance checks. It is used at startup to rebuild the in-memory
// books from the database.
func (e *Exchange) RestoreOrder(o *Order) {
	book := e.getOrCreateBook(o.Symbol)
	book.mu.Lock()
	defer book.mu.Unlock()
	book.placeMakerOrder(o)
}

func (ex *Exchange) GetTickers() []string {
	ex.mu.RLock()
	defer ex.mu.RUnlock()

	tickers := make([]string, 0, len(ex.books))

	for symbol := range ex.books {
		tickers = append(tickers, symbol)
	}

	return tickers
}

func (ex *Exchange) GetOrderBook(symbol string) *OrderBook {
	ex.mu.RLock()
	defer ex.mu.RUnlock()

	ob, exists := ex.books[symbol]
	if !exists {
		return nil
	}
	return ob
}

// CancelOrder removes a resting order for the given symbol from the
// matching engine. It does not touch the database — callers are
// responsible for persisting the cancellation and any refunds.
func (ex *Exchange) CancelOrder(symbol string, dbOrderID int) (*Order, error) {
	ex.mu.RLock()
	book, ok := ex.books[symbol]
	ex.mu.RUnlock()

	if !ok {
		return nil, errors.New("order book not found for symbol")
	}

	order := book.CancelOrder(dbOrderID)
	if order == nil {
		return nil, errors.New("order not found in order book (it may already be filled)")
	}

	return order, nil
}
