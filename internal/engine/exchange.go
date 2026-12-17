package engine

import (
	"Nexus/internal/services"
	"errors"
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

// botStartingBalance is the market-maker bot's in-memory cash.
const botStartingBalance = 10_000_000

// botUserID identifies orders placed by the in-memory market-maker bot.
const botUserID = "system_bot"

// botWallet holds the market-maker bot's cash. Bots on different symbols run
// in parallel and settlement runs on its own goroutine, so access is locked.
type botWallet struct {
	mu      sync.Mutex
	balance float64
}

func (w *botWallet) canAfford(amount float64) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.balance >= amount
}

func (w *botWallet) add(amount float64) {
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

	tradeSeq atomic.Int64 // last trade ID handed out

	bot botWallet

	transactionService  *services.TransactionService
	orderService        *services.OrderService
	postgresUserService *services.PostgresUserService
	costBasisService    *services.CostBasisService
	tradeService        *services.TradeService

	settlementChan chan SettlementJob
}

// NewExchange creates an exchange. Any service may be nil (as in benchmarks),
// in which case that part of settlement is skipped.
func NewExchange(
	transactionService *services.TransactionService,
	orderService *services.OrderService,
	postgresUserService *services.PostgresUserService,
	costBasisService *services.CostBasisService,
) *Exchange {
	ex := &Exchange{
		books:               make(map[string]*OrderBook),
		tapes:               make(map[string]*tradeTape),
		bot:                 botWallet{balance: botStartingBalance},
		transactionService:  transactionService,
		orderService:        orderService,
		postgresUserService: postgresUserService,
		costBasisService:    costBasisService,
		settlementChan:      make(chan SettlementJob, 10000), // buffer for bursts of fills
	}

	go ex.runSettlementWorker()
	return ex
}

// SetTradeService makes the exchange save every trade to the database. Call it
// before any order is routed.
func (e *Exchange) SetTradeService(ts *services.TradeService) {
	e.tradeService = ts
}

func (e *Exchange) runSettlementWorker() {
	for job := range e.settlementChan {
		e.processSettlementJob(job)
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
	if o.UserID == botUserID {
		if o.IsBuy && !e.bot.canAfford(float64(o.Quantity)*float64(o.Price)) {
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
			User:     o.UserID != botUserID || fill.MakerOrder.UserID != botUserID,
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

func (e *Exchange) processSettlementJob(job SettlementJob) {
	if e.tradeService != nil {
		t := job.Trade
		if err := e.tradeService.RecordTrade(t.Symbol, t.Price, t.Quantity, t.Side, t.User, t.Time); err != nil {
			log.Printf("ERROR: Failed to save %s trade: %v", t.Symbol, err)
		}
	}
	e.settleSide(job.MakerOrder, job.MatchedQuantity, job.Price)
	e.settleSide(job.TakerOrder, job.MatchedQuantity, job.Price)
}

// settleSide settles one side of a fill: qty shares of o traded at price.
func (e *Exchange) settleSide(o Order, qty int, price uint64) {
	amount := float64(qty) * float64(price)

	if e.transactionService != nil {
		if o.IsBuy {
			e.transactionService.RecordTransaction(o.UserID, o.Id, "trade", -amount)
		} else {
			e.transactionService.RecordTransaction(o.UserID, o.Id, "trade", amount)
		}
	}

	if o.UserID == botUserID {
		// The bot's cash lives in memory; nothing was reserved when it ordered.
		if o.IsBuy {
			e.bot.add(-amount)
		} else {
			e.bot.add(amount)
		}
		return
	}

	userID, err := strconv.Atoi(o.UserID)
	if err != nil {
		log.Printf("ERROR: Invalid non-numeric user ID %q on order %s", o.UserID, o.Id)
		return
	}

	if e.postgresUserService != nil && e.costBasisService != nil {
		if o.IsBuy {
			// The full limit price was reserved when the order was placed;
			// refund the difference when it fills at a better price.
			if refund := float64(qty)*float64(o.Price) - amount; refund > 0 {
				if err := e.postgresUserService.UpdateUserBalance(userID, refund); err != nil {
					log.Printf("ERROR: Failed to refund user %d: %v", userID, err)
				}
			}
			if err := e.costBasisService.RecordBuy(userID, o.Symbol, qty, float64(price)); err != nil {
				log.Printf("ERROR: Failed to add %d %s to user %d: %v", qty, o.Symbol, userID, err)
			}
		} else {
			// Remove the shares before releasing the sell order's reservation
			// (RecordFill below), so available shares are never overstated.
			realized, err := e.costBasisService.RecordSell(userID, o.Symbol, qty, float64(price))
			if err != nil {
				log.Printf("ERROR: Failed to remove %d %s from user %d: %v", qty, o.Symbol, userID, err)
			} else if realized != 0 {
				if err := e.postgresUserService.AddRealizedPL(userID, realized); err != nil {
					log.Printf("ERROR: Failed to update realized P&L for user %d: %v", userID, err)
				}
			}
			if err := e.postgresUserService.UpdateUserBalance(userID, amount); err != nil {
				log.Printf("ERROR: Failed to credit user %d for sale: %v", userID, err)
			}
		}
	}

	if e.orderService != nil && o.DBOrderID > 0 {
		if err := e.orderService.RecordFill(o.DBOrderID, qty); err != nil {
			log.Printf("ERROR: Failed to record fill on order %d: %v", o.DBOrderID, err)
		}
	}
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
