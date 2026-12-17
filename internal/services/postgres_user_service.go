package services

import (
	"database/sql"
	"errors"
	"fmt"

	"Nexus/internal/models"
	"golang.org/x/crypto/bcrypt"
)

type PostgresUserService struct {
	db *sql.DB
}

func NewPostgresUserService(db *sql.DB) *PostgresUserService {
	return &PostgresUserService{db: db}
}

func (s *PostgresUserService) RegisterUser(user models.UserRegistration) (*models.PostgresUser, error) {
	// Check if username or email already exists
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM users WHERE username = $1 OR email = $2", user.Username, user.Email).Scan(&count)
	if err != nil {
		return nil, fmt.Errorf("failed to check existing user: %v", err)
	}
	if count > 0 {
		return nil, errors.New("username or email already exists")
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %v", err)
	}

	// Create the user with no cash, then fund the account through the ledger,
	// in one transaction.
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %v", err)
	}
	defer tx.Rollback()

	var postgresUser models.PostgresUser
	err = tx.QueryRow(`
		INSERT INTO users (username, email, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, username, email, created_at, updated_at`,
		user.Username, user.Email, string(hashedPassword),
	).Scan(&postgresUser.ID, &postgresUser.Username, &postgresUser.Email, &postgresUser.CreatedAt, &postgresUser.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to create user: %v", err)
	}

	if err := postJournal(tx, "signup", fmt.Sprintf("user:%d", postgresUser.ID),
		Entry{AccountFunding, 0, -StartingBalanceCents},
		Entry{AccountCash, postgresUser.ID, StartingBalanceCents}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to create user: %v", err)
	}
	postgresUser.Balance = StartingBalanceCents
	return &postgresUser, nil
}

func (s *PostgresUserService) AuthenticateUser(login models.UserLogin) (*models.PostgresUser, error) {
	var user models.PostgresUser
	err := s.db.QueryRow(`
		SELECT id, username, email, password_hash, balance_cents, profit_cents, loss_cents, created_at, updated_at
		FROM users WHERE email = $1`,
		login.Email,
	).Scan(
		&user.ID, &user.Username, &user.Email, &user.PasswordHash,
		&user.Balance, &user.Profit, &user.Loss, &user.CreatedAt, &user.UpdatedAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("invalid email or password")
		}
		return nil, fmt.Errorf("failed to fetch user: %v", err)
	}

	// Compare password hash
	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(login.Password))
	if err != nil {
		return nil, errors.New("invalid email or password")
	}

	return &user, nil
}

func (s *PostgresUserService) GetUserByID(userID int) (*models.PostgresUser, error) {
	var user models.PostgresUser
	err := s.db.QueryRow(`
		SELECT id, username, email, balance_cents, profit_cents, loss_cents, created_at, updated_at
		FROM users WHERE id = $1`,
		userID,
	).Scan(
		&user.ID, &user.Username, &user.Email,
		&user.Balance, &user.Profit, &user.Loss, &user.CreatedAt, &user.UpdatedAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("user not found")
		}
		return nil, fmt.Errorf("failed to fetch user: %v", err)
	}

	return &user, nil
}

// GetHoldings returns the shares the user owns per symbol (only non-zero
// positions). cost_basis is the single source of truth for holdings: trade
// settlement updates it on every fill.
func (s *PostgresUserService) GetHoldings(userID int) (map[string]int, error) {
	rows, err := s.db.Query(`
		SELECT symbol, quantity FROM cost_basis
		WHERE user_id = $1 AND quantity > 0`, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch holdings: %v", err)
	}
	defer rows.Close()

	holdings := make(map[string]int)
	for rows.Next() {
		var symbol string
		var quantity int
		if err := rows.Scan(&symbol, &quantity); err != nil {
			return nil, fmt.Errorf("failed to scan holding: %v", err)
		}
		holdings[symbol] = quantity
	}
	return holdings, rows.Err()
}
