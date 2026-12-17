package api

import (
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"Nexus/internal/models"
	"Nexus/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

var jwtSecret []byte

func init() {
	// Initialize with empty value, will be set by SetJWTSecret
	jwtSecret = []byte("")
}

// SetJWTSecret sets the JWT secret after environment variables are loaded
func SetJWTSecret(secret string) {
	jwtSecret = []byte(secret)
	if len(jwtSecret) == 0 {
		log.Fatal("JWT_SECRET environment variable is not set")
	}
}

type AuthClaims struct {
	UserID int `json:"user_id"`
	jwt.RegisteredClaims
}

func RegisterHandler(postgresUserService *services.PostgresUserService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req models.UserRegistration
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request data"})
			return
		}

		// Validate input
		if req.Username == "" || req.Email == "" || req.Password == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Username, email, and password are required"})
			return
		}

		if len(req.Password) < 8 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Password must be at least 8 characters"})
			return
		}

		// Register user
		user, err := postgresUserService.RegisterUser(req)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		// Generate JWT token
		token, err := generateJWTToken(user.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
			return
		}

		c.JSON(http.StatusCreated, gin.H{
			"user":  user,
			"token": token,
		})
	}
}

const (
	maxFailedLogins   = 10
	failedLoginWindow = 15 * time.Minute
)

// loginLimiter counts failed logins per email to slow down password guessing.
// It is keyed by email rather than IP because behind a hosting proxy every
// client can appear to come from the same address.
type loginLimiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{failures: make(map[string][]time.Time)}
}

// recent drops expired failures for key and returns how many remain. Caller holds mu.
func (l *loginLimiter) recent(key string, now time.Time) int {
	kept := l.failures[key][:0]
	for _, t := range l.failures[key] {
		if now.Sub(t) < failedLoginWindow {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.failures, key)
	} else {
		l.failures[key] = kept
	}
	return len(kept)
}

func (l *loginLimiter) blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.recent(key, time.Now()) >= maxFailedLogins
}

func (l *loginLimiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.recent(key, now)
	l.failures[key] = append(l.failures[key], now)
}

func (l *loginLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, key)
}

func LoginHandler(postgresUserService *services.PostgresUserService) gin.HandlerFunc {
	limiter := newLoginLimiter()
	return func(c *gin.Context) {
		var req models.UserLogin
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request data"})
			return
		}

		key := strings.ToLower(strings.TrimSpace(req.Email))
		if limiter.blocked(key) {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "Too many failed login attempts. Try again in 15 minutes."})
			return
		}

		// Authenticate user
		user, err := postgresUserService.AuthenticateUser(req)
		if err != nil {
			limiter.fail(key)
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid email or password"})
			return
		}
		limiter.reset(key)

		// Generate JWT token
		token, err := generateJWTToken(user.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"user":  user,
			"token": token,
		})
	}
}

func MeHandler(postgresUserService *services.PostgresUserService) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get user ID from JWT claims
		userID, exists := c.Get("userID")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
			return
		}

		// Get user from database
		user, err := postgresUserService.GetUserByID(userID.(int))
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
			return
		}

		response := models.UserResponse{
			// Return user response (without password hash)
			ID:        user.ID,
			Username:  user.Username,
			Email:     user.Email,
			Balance:   user.Balance,
			Profit:    user.Profit,
			Loss:      user.Loss,
			CreatedAt: user.CreatedAt,
		}

		c.JSON(http.StatusOK, gin.H{"user": response})
	}
}

func generateJWTToken(userID int) (string, error) {
	claims := AuthClaims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)), // Token expires in 24 hours
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(jwtSecret)
}

func JWTAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get Authorization header
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Authorization header required"})
			c.Abort()
			return
		}

		// Extract token from "Bearer <token>" format
		tokenString := ""
		if len(authHeader) > 7 && authHeader[:7] == "Bearer " {
			tokenString = authHeader[7:]
		} else {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid authorization header format"})
			c.Abort()
			return
		}

		// Parse and validate token
		token, err := jwt.ParseWithClaims(tokenString, &AuthClaims{}, func(token *jwt.Token) (interface{}, error) {
			return jwtSecret, nil
		}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))

		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			c.Abort()
			return
		}

		if !token.Valid {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			c.Abort()
			return
		}

		// Set user ID in context for other handlers
		if claims, ok := token.Claims.(*AuthClaims); ok {
			c.Set("userID", claims.UserID)
			c.Next()
		} else {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token claims"})
			c.Abort()
		}
	}
}
