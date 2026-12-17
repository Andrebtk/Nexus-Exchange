package api

import (
	"Nexus/internal/engine"
	"Nexus/internal/services"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// HealthHandler is a liveness check for the hosting platform.
func HealthHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func GetTickersHandler(ex *engine.Exchange) gin.HandlerFunc {
	return func(c *gin.Context) {
		tickers := ex.GetTickers()

		c.JSON(http.StatusOK, gin.H{
			"total":   len(tickers),
			"tickers": tickers,
		})
	}
}

// queryInt reads an integer query parameter, clamped to [1, max], with a default.
func queryInt(c *gin.Context, name string, def, max int) int {
	n, err := strconv.Atoi(c.Query(name))
	if err != nil || n < 1 {
		return def
	}
	if n > max {
		return max
	}
	return n
}

// GetTradesHandler returns a symbol's most recent trades, newest first.
// Query: symbol (required), limit (default 50, max 200), users=1 for only
// trades that involve a real user (not bot against bot).
func GetTradesHandler(ex *engine.Exchange) gin.HandlerFunc {
	return func(c *gin.Context) {
		symbol := c.Query("symbol")
		if symbol == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Missing symbol parameter"})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"symbol": symbol,
			"trades": ex.RecentTrades(symbol, queryInt(c, "limit", 50, 200), c.Query("users") == "1"),
		})
	}
}

// candleIntervals are the chart intervals the API accepts.
var candleIntervals = map[string]time.Duration{
	"5s":  5 * time.Second,
	"15s": 15 * time.Second,
	"1m":  time.Minute,
	"5m":  5 * time.Minute,
	"15m": 15 * time.Minute,
}

// GetCandlesHandler returns OHLCV candles built from a symbol's trades,
// oldest first. Query: symbol (required), interval (5s, 15s, 1m, 5m or 15m;
// default 1m), limit (default 120, max 500).
func GetCandlesHandler(ex *engine.Exchange) gin.HandlerFunc {
	return func(c *gin.Context) {
		symbol := c.Query("symbol")
		if symbol == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Missing symbol parameter"})
			return
		}
		name := c.DefaultQuery("interval", "1m")
		interval, ok := candleIntervals[name]
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "interval must be one of 5s, 15s, 1m, 5m, 15m"})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"symbol":   symbol,
			"interval": name,
			"candles":  ex.Candles(symbol, interval, queryInt(c, "limit", 120, 500)),
		})
	}
}

func GetOrderBookHandler(ex *engine.Exchange) gin.HandlerFunc {
	return func(c *gin.Context) {

		symbol := c.Query("symbol")
		if symbol == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Missing symbol parameter"})
			return
		}

		ob := ex.GetOrderBook(symbol)
		if ob == nil {
			c.JSON(http.StatusOK, gin.H{
				"bids":   []interface{}{},
				"asks":   []interface{}{},
				"spread": 0,
			})
			return
		}

		type PriceLevel struct {
			Price    float64 `json:"price"`
			Quantity int     `json:"quantity"`
		}

		// Snapshot reads the book under its lock; iterating ob.Bids/ob.Asks
		// directly here would race with the matching engine and crash the server.
		rawBids, rawAsks := ob.Snapshot()
		bids := make([]PriceLevel, 0, len(rawBids))
		for _, l := range rawBids {
			bids = append(bids, PriceLevel{Price: float64(l.Price), Quantity: l.Quantity})
		}
		asks := make([]PriceLevel, 0, len(rawAsks))
		for _, l := range rawAsks {
			asks = append(asks, PriceLevel{Price: float64(l.Price), Quantity: l.Quantity})
		}

		spread := 0.0
		if len(bids) > 0 && len(asks) > 0 {
			spread = asks[0].Price - bids[0].Price
		}

		c.JSON(http.StatusOK, gin.H{
			"bids":   bids,
			"asks":   asks,
			"spread": spread,
		})
	}
}

// orderErrorStatus maps an order placement error to an HTTP status.
func orderErrorStatus(err error) int {
	if errors.Is(err, services.ErrSelfTrade) {
		return http.StatusConflict
	}
	return http.StatusBadRequest
}

// authUserID returns the user ID set by JWTAuthMiddleware.
func authUserID(c *gin.Context) (int, bool) {
	v, exists := c.Get("userID")
	if !exists {
		return 0, false
	}
	id, ok := v.(int)
	return id, ok && id > 0
}

// GetProfitLossHandler returns realized P&L for the authenticated user.
func GetProfitLossHandler(postgresUserService *services.PostgresUserService) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := authUserID(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
			return
		}

		user, err := postgresUserService.GetUserByID(userID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"user_id": userID,
			"profit":  user.Profit,
			"loss":    user.Loss,
			"net":     user.Profit + user.Loss,
		})
	}
}

func GetActiveOrdersHandler(orderService *services.OrderService) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := authUserID(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
			return
		}

		orders, err := orderService.GetActiveOrders(userID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch active orders"})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"user_id":       userID,
			"active_orders": orders,
		})
	}
}

func GetOrderHistoryHandler(orderService *services.OrderService) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := authUserID(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
			return
		}

		orders, err := orderService.GetOrderHistory(userID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch order history"})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"user_id":       userID,
			"order_history": orders,
		})
	}
}

func PlaceOrderHandler(ex *engine.Exchange, orderService *services.OrderService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var order struct {
			Symbol   string  `json:"symbol"`
			IsBuy    bool    `json:"isBuy"`
			Quantity int     `json:"quantity"`
			Price    float64 `json:"price"`
		}

		if err := c.ShouldBindJSON(&order); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid order data"})
			return
		}

		if order.Symbol == "" || order.Quantity <= 0 || order.Price <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid order parameters: symbol, quantity and price are required"})
			return
		}
		// The engine matches whole-dollar prices; a fractional price would be
		// charged in full but matched truncated, losing the cents.
		if order.Price != math.Trunc(order.Price) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Price must be a whole number of dollars"})
			return
		}

		// The acting user always comes from the verified JWT, never from the request body.
		userIDInt, ok := authUserID(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
			return
		}
		userID := strconv.Itoa(userIDInt)

		var dbOrder *services.Order
		var dbOrderID int

		if order.IsBuy {
			// Atomically check balance, deduct, and create order
			var err error
			dbOrder, err = orderService.PlaceBuyOrderAtomically(userIDInt, order.Symbol, order.Quantity, order.Price)
			if err != nil {
				c.JSON(orderErrorStatus(err), gin.H{"error": err.Error()})
				return
			}
			dbOrderID = dbOrder.ID
			log.Printf("INFO: Created order %d in database for user %d", dbOrderID, userIDInt)
		} else {
			// Atomically check stock ownership and create order
			var err error
			dbOrder, err = orderService.PlaceSellOrderAtomically(userIDInt, order.Symbol, order.Quantity, order.Price)
			if err != nil {
				c.JSON(orderErrorStatus(err), gin.H{"error": err.Error()})
				return
			}
			dbOrderID = dbOrder.ID
			log.Printf("INFO: Created order %d in database for user %d", dbOrderID, userIDInt)
		}

		// Hand the order to the matching engine
		engineOrder := &engine.Order{
			Id:        fmt.Sprintf("order_%d", dbOrderID), // unique: DB primary key
			Symbol:    order.Symbol,
			IsBuy:     order.IsBuy,
			Quantity:  order.Quantity,
			Price:     uint64(order.Price),
			TimeStamp: time.Now(),
			UserID:    userID,
			DBOrderID: dbOrderID,
		}

		ex.RouteOrder(engineOrder)

		c.JSON(http.StatusOK, gin.H{
			"message": "Order placed successfully",
			"order": gin.H{
				"symbol": order.Symbol,
				"type": func() string {
					if order.IsBuy {
						return "BUY"
					}
					return "SELL"
				}(),
				"quantity": order.Quantity,
				"price":    order.Price,
				"user_id":  userID,
			},
		})
	}
}

func CancelOrderHandler(ex *engine.Exchange, orderService *services.OrderService, postgresUserService *services.PostgresUserService) gin.HandlerFunc {
	return func(c *gin.Context) {
		orderIDParam := c.Param("id")
		if orderIDParam == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Missing order ID parameter"})
			return
		}

		orderIDInt, err := strconv.Atoi(orderIDParam)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid order ID"})
			return
		}

		userIDInterface, exists := c.Get("userID")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
			return
		}
		authUserID := userIDInterface.(int)

		order, err := orderService.GetOrderByID(orderIDInt)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "Order not found"})
			return
		}

		if order.UserID != authUserID {
			c.JSON(http.StatusForbidden, gin.H{"error": "You do not have permission to cancel this order"})
			return
		}

		if order.Status != "active" {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Cannot cancel order with status '%s'", order.Status)})
			return
		}

		// Remove the resting order from the live matching engine first.
		// If this fails, the order was likely just matched — don't touch the DB.
		liveOrder, err := ex.CancelOrder(order.Symbol, orderIDInt)
		if err != nil {
			log.Printf("WARNING: Failed to remove order %d from live order book: %v", orderIDInt, err)
			c.JSON(http.StatusConflict, gin.H{
				"error": "Order could not be cancelled — it may have just been matched. Please refresh.",
			})
			return
		}

		if err := orderService.CancelOrder(orderIDInt); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to cancel order"})
			return
		}

		// BUY orders had funds deducted upfront when placed — refund them.
		// SELL orders never had balance credited or stock deducted upfront
		// (that only happens on fill), so there's nothing to refund there.
		if order.OrderType == "BUY" && liveOrder != nil {
			// Refund based on the REMAINING quantity in the live order book,
			// because partial fills have already been settled and refunded!
			refundAmount := float64(liveOrder.Quantity) * order.Price
			if err := postgresUserService.UpdateUserBalance(authUserID, refundAmount); err != nil {
				log.Printf("WARNING: Failed to refund balance for cancelled order %d: %v", orderIDInt, err)
			} else {
				log.Printf("INFO: Successfully refunded $%.2f to user %d for cancelled order %d", refundAmount, authUserID, orderIDInt)
			}
		}

		log.Printf("INFO: Order %d cancelled by user %d", orderIDInt, authUserID)

		c.JSON(http.StatusOK, gin.H{
			"message":  "Order cancelled successfully",
			"order_id": orderIDInt,
		})
	}
}

func ProfileHandler(postgresUserService *services.PostgresUserService) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get user ID from JWT token
		userIDInterface, exists := c.Get("userID")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
			return
		}

		userID := userIDInterface.(int)

		// Get user from database
		user, err := postgresUserService.GetUserByID(userID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"user": gin.H{
				"id":         user.ID,
				"username":   user.Username,
				"email":      user.Email,
				"balance":    user.Balance,
				"created_at": user.CreatedAt,
				"profit":     user.Profit,
				"loss":       user.Loss,
			},
		})
	}
}

func GetCurrentStockPricesHandler(ex *engine.Exchange) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get all symbols from the exchange
		symbols := ex.GetTickers()

		// Build current prices map
		currentPrices := make(map[string]float64)
		for _, symbol := range symbols {
			// Get the current best bid price (what you can sell at)
			ob := ex.GetOrderBook(symbol)
			var bids []engine.PriceLevel
			if ob != nil {
				bids, _ = ob.Snapshot()
			}
			if len(bids) > 0 {
				// Best bid (highest buy price) is first in the snapshot
				currentPrices[symbol] = float64(bids[0].Price)
			} else {
				// Fallback to a reasonable default if no orders
				currentPrices[symbol] = 100.00
			}
		}

		c.JSON(http.StatusOK, gin.H{
			"current_prices": currentPrices,
		})
	}
}

func GetStockOwnershipHandler(postgresUserService *services.PostgresUserService, orderService *services.OrderService) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get user ID from JWT token
		userIDInterface, exists := c.Get("userID")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
			return
		}

		userID := userIDInterface.(int)

		holdings, err := postgresUserService.GetHoldings(userID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch stock ownership"})
			return
		}

		// Report shares available to sell: owned minus those in open sell orders.
		stockOwnership := make(map[string]int)
		for symbol, owned := range holdings {
			reserved, err := orderService.GetActiveSellQuantity(userID, symbol)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch stock ownership"})
				return
			}
			if available := owned - reserved; available > 0 {
				stockOwnership[symbol] = available
			}
		}

		c.JSON(http.StatusOK, gin.H{
			"user_id":         userID,
			"stock_ownership": stockOwnership,
		})
	}
}

// defaultAllowedOrigins is used when ALLOWED_ORIGIN is not set.
const defaultAllowedOrigins = "http://localhost:5173,https://nexus-trading-app.vercel.app"

// CORSMiddleware allows browser requests only from the origins listed in
// ALLOWED_ORIGIN (comma-separated). Set it to "*" to allow any origin.
func CORSMiddleware() gin.HandlerFunc {
	raw := os.Getenv("ALLOWED_ORIGIN")
	if raw == "" {
		raw = defaultAllowedOrigins
	}
	allowAll := false
	allowed := make(map[string]bool)
	for _, o := range strings.Split(raw, ",") {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o == "*" {
			allowAll = true
		} else if o != "" {
			allowed[o] = true
		}
	}

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		h := c.Writer.Header()
		h.Add("Vary", "Origin")
		if allowAll {
			h.Set("Access-Control-Allow-Origin", "*")
		} else if allowed[origin] {
			h.Set("Access-Control-Allow-Origin", origin)
		}
		h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func StartAPI(ex *engine.Exchange, orderService *services.OrderService, userService *services.PostgresUserService, leaderboardService *services.LeaderboardService) {
	// Release mode unless GIN_MODE says otherwise (e.g. GIN_MODE=debug locally).
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	router := gin.New()
	// Don't log the endpoints the UI polls every second; they would bury
	// everything else in the logs.
	router.Use(gin.LoggerWithConfig(gin.LoggerConfig{
		SkipPaths: []string{"/", "/health", "/testing", "/book", "/trades", "/candles", "/current-prices", "/orders/active", "/profit-loss", "/auth/me", "/auth/stock-ownership", "/leaderboard"},
	}), gin.Recovery())
	router.SetTrustedProxies(nil)
	router.Use(CORSMiddleware())

	// Public routes
	router.GET("/", HealthHandler) // hosting health checks often probe the root
	router.GET("/health", HealthHandler)
	router.GET("/testing", HealthHandler) // kept for existing health checks
	router.GET("/tickers", GetTickersHandler(ex))
	router.GET("/book", GetOrderBookHandler(ex))
	router.GET("/trades", GetTradesHandler(ex))
	router.GET("/candles", GetCandlesHandler(ex))
	router.GET("/leaderboard", GetLeaderboardHandler(ex, leaderboardService))
	router.GET("/current-prices", GetCurrentStockPricesHandler(ex))

	// Order routes (require authentication)
	router.GET("/orders/active", JWTAuthMiddleware(), GetActiveOrdersHandler(orderService))
	router.GET("/orders/history", JWTAuthMiddleware(), GetOrderHistoryHandler(orderService))
	router.GET("/profit-loss", JWTAuthMiddleware(), GetProfitLossHandler(userService))
	router.POST("/order", JWTAuthMiddleware(), PlaceOrderHandler(ex, orderService))
	router.POST("/orders/:id/cancel", JWTAuthMiddleware(), CancelOrderHandler(ex, orderService, userService))

	// Authentication routes
	authGroup := router.Group("/auth")
	{
		authGroup.POST("/register", RegisterHandler(userService))
		authGroup.POST("/login", LoginHandler(userService))
		authGroup.GET("/me", JWTAuthMiddleware(), MeHandler(userService))
		authGroup.GET("/profile", JWTAuthMiddleware(), ProfileHandler(userService))
		authGroup.GET("/stock-ownership", JWTAuthMiddleware(), GetStockOwnershipHandler(userService, orderService))
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	if err := router.Run("0.0.0.0:" + port); err != nil {
		log.Fatalf("HTTP server stopped: %v", err)
	}
}
