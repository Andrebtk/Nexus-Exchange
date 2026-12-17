package main

import (
	"fmt"
	"log"
	"math"
	"math/rand"
	"os"
	"strconv"
	"time"

	"Nexus/internal/api"
	"Nexus/internal/database"
	"Nexus/internal/engine"
	"Nexus/internal/oracle"
	"Nexus/internal/services"

	"github.com/joho/godotenv"
)

// marketMakerBot places a small random order near the oracle price every two
// seconds, so the books always have liquidity to trade against.
func marketMakerBot(ex *engine.Exchange, symbol string, fallbackPrice uint64, po *oracle.PriceOracle) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		// The oracle caches prices in memory, so this makes no API call.
		basePrice := float64(fallbackPrice)
		if p, ok := po.GetPrice(symbol); ok {
			basePrice = p
		}

		// Quote within $2 of the oracle price, in whole dollars so the book
		// stays readable. Prices are in cents.
		variation := int64(rand.Intn(5)) - 2
		price := uint64((int64(math.Round(basePrice)) + variation) * 100)

		ex.RouteOrder(&engine.Order{
			Id:        fmt.Sprintf("bot_maker_%s_%d", symbol, time.Now().UnixNano()),
			UserID:    "system_bot",
			Symbol:    symbol,
			IsBuy:     rand.Intn(2) == 0,
			Quantity:  rand.Intn(15) + 1,
			Price:     price,
			TimeStamp: time.Now(),
		})
	}
}

// loadEnv loads a .env file if one exists (trying a few locations so it works
// from any working directory). Variables already set in the environment win.
func loadEnv() {
	for _, file := range []string{".env", "../.env", "../../.env"} {
		if err := godotenv.Load(file); err == nil {
			log.Printf("Loaded .env file from: %s", file)
			return
		}
	}
	log.Println("No .env file found, using process environment variables")
}

// restoreOrderBooks rebuilds the in-memory books from the orders still open in the database.
func restoreOrderBooks(ex *engine.Exchange, orderService *services.OrderService) {
	activeOrders, err := orderService.GetAllActiveOrders()
	if err != nil {
		log.Printf("ERROR: Failed to load active orders from DB: %v", err)
		return
	}

	restored := 0
	for _, dbOrder := range activeOrders {
		if dbOrder.Remaining() <= 0 {
			continue
		}
		createdAt, err := time.Parse(time.RFC3339, dbOrder.CreatedAt)
		if err != nil {
			createdAt = time.Now()
		}
		ex.RestoreOrder(&engine.Order{
			Id:        fmt.Sprintf("order_restored_%d", dbOrder.ID),
			Symbol:    dbOrder.Symbol,
			IsBuy:     dbOrder.OrderType == "BUY",
			Quantity:  dbOrder.Remaining(),
			Price:     uint64(dbOrder.Price), // cents
			TimeStamp: createdAt,
			UserID:    strconv.Itoa(dbOrder.UserID),
			DBOrderID: dbOrder.ID,
		})
		restored++
	}
	log.Printf("Restored %d active orders into the matching engine", restored)
}

// tradeHistoryWindow is how much trade history is loaded into memory at
// startup and kept in the database.
const (
	tradeHistoryWindow = 24 * time.Hour
	tradeRetention     = 7 * 24 * time.Hour
)

// loadTradeHistory fills the in-memory trade tapes from the database, so the
// chart and recent trades survive a restart.
func loadTradeHistory(ex *engine.Exchange, ts *services.TradeService) {
	stored, err := ts.TradesSince(time.Now().Add(-tradeHistoryWindow))
	if err != nil {
		log.Printf("WARNING: Could not load trade history: %v", err)
		return
	}
	trades := make([]engine.Trade, len(stored))
	for i, t := range stored {
		trades[i] = engine.Trade{ID: t.ID, Symbol: t.Symbol, Price: uint64(t.Price), Quantity: t.Quantity, Side: t.TakerSide, User: t.User, Time: t.ExecutedAt}
	}
	ex.LoadTrades(trades)
	log.Printf("Loaded %d trades from the last %s", len(trades), tradeHistoryWindow)

	// Trade IDs are settlement's idempotency key, so they must never repeat,
	// even after a quiet day with no trades in the window above.
	lastID, err := ts.LastTradeID()
	if err != nil {
		log.Fatalf("Could not read the last trade ID: %v", err)
	}
	ex.SetLastTradeID(lastID)
}

// reconcileLedger checks balances against the ledger and logs any discrepancy.
func reconcileLedger(ls *services.LedgerService) {
	problems, err := ls.Reconcile()
	if err != nil {
		log.Printf("WARNING: Ledger reconciliation could not run: %v", err)
		return
	}
	if len(problems) == 0 {
		log.Println("Ledger reconciled: every balance matches the ledger")
		return
	}
	for _, p := range problems {
		log.Printf("ERROR: Ledger mismatch: %s", p)
	}
}

// pruneOldTrades deletes trades past the retention period, now and then hourly.
func pruneOldTrades(ts *services.TradeService) {
	for {
		if n, err := ts.DeleteTradesBefore(time.Now().Add(-tradeRetention)); err != nil {
			log.Printf("WARNING: Could not prune old trades: %v", err)
		} else if n > 0 {
			log.Printf("Pruned %d trades older than %s", n, tradeRetention)
		}
		time.Sleep(time.Hour)
	}
}

func main() {
	loadEnv()

	// Fail fast on a missing JWT secret: a default would let anyone forge tokens.
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		log.Fatal("JWT_SECRET environment variable is required (see .env.example)")
	}

	log.Println("Starting Nexus matching engine...")

	db, err := database.InitDB()
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer database.CloseDB()

	userService := services.NewPostgresUserService(db)
	orderService := services.NewOrderService(db)
	ex := engine.NewExchange(services.NewSettlementService(db))
	tradeService := services.NewTradeService(db)
	loadTradeHistory(ex, tradeService)
	go pruneOldTrades(tradeService)
	restoreOrderBooks(ex, orderService)

	// Check the books at startup and then hourly, each time once every
	// matched fill has been settled.
	ledger := services.NewLedgerService(db)
	reconcileLedger(ledger)
	go func() {
		for range time.Tick(time.Hour) {
			ex.WhenSettled(func() { reconcileLedger(ledger) })
		}
	}()

	oracleKey := os.Getenv("TWELVEDATA_API_KEY")
	po := oracle.NewPriceOracle(oracleKey)
	if oracleKey == "" {
		log.Println("WARNING: TWELVEDATA_API_KEY is not set; live prices disabled, bots will use fallback prices")
	} else {
		go po.RunPriceUpdater([]string{"AAPL", "MSFT", "NVDA", "TSLA"})
	}

	log.Println("Starting market-maker bots...")
	go marketMakerBot(ex, "AAPL", 150, po)
	go marketMakerBot(ex, "MSFT", 400, po)
	go marketMakerBot(ex, "NVDA", 120, po)
	go marketMakerBot(ex, "TSLA", 200, po)

	api.SetJWTSecret(jwtSecret)
	api.StartAPI(ex, orderService, userService, services.NewLeaderboardService(db))
}
