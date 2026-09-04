package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"

	"github.com/tomkqwe/gophermarkt/internal/model"
)

// ErrUserExists reports an attempt to create a user with an occupied login.
var ErrUserExists = errors.New("user already exists")

// ErrUserNotFound reports a missing user lookup result.
var ErrUserNotFound = errors.New("user not found")

// ErrInsufficientFunds reports an attempt to withdraw more points than available.
var ErrInsufficientFunds = errors.New("insufficient funds")

// AddOrderResult describes ownership state after an order upload attempt.
type AddOrderResult int

const (
	// AddOrderCreated means the order was stored for the current user.
	AddOrderCreated AddOrderResult = iota
	// AddOrderAlreadyOwned means the same user uploaded this order earlier.
	AddOrderAlreadyOwned
	// AddOrderOwnedByAnotherUser means another user uploaded this order earlier.
	AddOrderOwnedByAnotherUser
)

// Store provides PostgreSQL-backed persistence for the application.
type Store struct {
	db *sql.DB
}

// New opens a PostgreSQL connection and applies the application schema.
func New(ctx context.Context, dsn string) (*Store, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)

	store := &Store{db: db}
	if err := store.Ping(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := store.Migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}

	return store, nil
}

// NewWithDB wraps an existing database handle.
func NewWithDB(db *sql.DB) *Store {
	return &Store{db: db}
}

// Close closes the underlying database connection pool.
func (s *Store) Close() error {
	return s.db.Close()
}

// Ping verifies that the database is reachable.
func (s *Store) Ping(ctx context.Context) error {
	if err := s.db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping postgres: %w", err)
	}
	return nil
}

// Migrate creates the database schema required by the application.
func (s *Store) Migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, schemaSQL)
	if err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	return nil
}

// CreateUser inserts a user and returns the persisted record.
func (s *Store) CreateUser(ctx context.Context, login string, passwordHash []byte) (model.User, error) {
	var user model.User
	var storedHash string
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO users (login, password_hash)
		VALUES ($1, $2)
		RETURNING id, login, password_hash, created_at
	`, login, string(passwordHash)).Scan(&user.ID, &user.Login, &storedHash, &user.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return model.User{}, ErrUserExists
		}
		return model.User{}, fmt.Errorf("create user: %w", err)
	}

	user.PasswordHash = []byte(storedHash)
	return user, nil
}

// UserByLogin returns a user by login.
func (s *Store) UserByLogin(ctx context.Context, login string) (model.User, error) {
	var user model.User
	var storedHash string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, login, password_hash, created_at
		FROM users
		WHERE login = $1
	`, login).Scan(&user.ID, &user.Login, &storedHash, &user.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.User{}, ErrUserNotFound
		}
		return model.User{}, fmt.Errorf("select user by login: %w", err)
	}

	user.PasswordHash = []byte(storedHash)
	return user, nil
}

// AddOrder stores a new order or reports who already owns it.
func (s *Store) AddOrder(ctx context.Context, userID int64, number string) (AddOrderResult, error) {
	var uploadedAt time.Time
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO orders (number, user_id, status)
		VALUES ($1, $2, $3)
		ON CONFLICT (number) DO NOTHING
		RETURNING uploaded_at
	`, number, userID, model.OrderStatusNew).Scan(&uploadedAt)
	if err == nil {
		return AddOrderCreated, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("insert order: %w", err)
	}

	order, err := s.OrderByNumber(ctx, number)
	if err != nil {
		return 0, err
	}
	if order.UserID == userID {
		return AddOrderAlreadyOwned, nil
	}
	return AddOrderOwnedByAnotherUser, nil
}

// OrderByNumber returns an order by its globally unique number.
func (s *Store) OrderByNumber(ctx context.Context, number string) (model.Order, error) {
	var order model.Order
	var accrual sql.NullFloat64
	err := s.db.QueryRowContext(ctx, `
		SELECT number, user_id, status, accrual, uploaded_at
		FROM orders
		WHERE number = $1
	`, number).Scan(&order.Number, &order.UserID, &order.Status, &accrual, &order.UploadedAt)
	if err != nil {
		return model.Order{}, fmt.Errorf("select order by number: %w", err)
	}
	if accrual.Valid {
		order.Accrual = &accrual.Float64
	}
	return order, nil
}

// ListUserOrders returns user orders sorted from newest to oldest.
func (s *Store) ListUserOrders(ctx context.Context, userID int64) ([]model.Order, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT number, user_id, status, accrual, uploaded_at
		FROM orders
		WHERE user_id = $1
		ORDER BY uploaded_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list user orders: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	orders, err := scanOrders(rows)
	if err != nil {
		return nil, fmt.Errorf("scan user orders: %w", err)
	}
	return orders, nil
}

// ListPendingOrders returns orders that still require polling from the accrual system.
func (s *Store) ListPendingOrders(ctx context.Context, limit int) ([]model.Order, error) {
	if limit <= 0 {
		limit = 10
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT number, user_id, status, accrual, uploaded_at
		FROM orders
		WHERE status IN ($1, $2)
		ORDER BY uploaded_at ASC
		LIMIT $3
	`, model.OrderStatusNew, model.OrderStatusProcessing, limit)
	if err != nil {
		return nil, fmt.Errorf("list pending orders: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	orders, err := scanOrders(rows)
	if err != nil {
		return nil, fmt.Errorf("scan pending orders: %w", err)
	}
	return orders, nil
}

// UpdateOrderAccrual stores the latest accrual status for an order.
func (s *Store) UpdateOrderAccrual(ctx context.Context, number string, status model.OrderStatus, accrual *float64) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE orders
		SET status = $2, accrual = $3, updated_at = now()
		WHERE number = $1
	`, number, status, accrual)
	if err != nil {
		return fmt.Errorf("update order accrual: %w", err)
	}
	return nil
}

// Balance returns the current and total withdrawn points for a user.
func (s *Store) Balance(ctx context.Context, userID int64) (model.Balance, error) {
	balance, err := balance(ctx, s.db, userID)
	if err != nil {
		return model.Balance{}, fmt.Errorf("select balance: %w", err)
	}
	return balance, nil
}

// Withdraw atomically registers a points withdrawal for a user.
func (s *Store) Withdraw(ctx context.Context, userID int64, orderNumber string, sum float64) (model.Withdrawal, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Withdrawal{}, fmt.Errorf("begin withdraw: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, userID); err != nil {
		return model.Withdrawal{}, fmt.Errorf("lock user balance: %w", err)
	}

	userBalance, err := balance(ctx, tx, userID)
	if err != nil {
		return model.Withdrawal{}, fmt.Errorf("select balance for withdraw: %w", err)
	}
	if userBalance.Current+0.000000001 < sum {
		return model.Withdrawal{}, ErrInsufficientFunds
	}

	var withdrawal model.Withdrawal
	err = tx.QueryRowContext(ctx, `
		INSERT INTO withdrawals (user_id, order_number, sum)
		VALUES ($1, $2, $3)
		RETURNING id, user_id, order_number, sum, processed_at
	`, userID, orderNumber, sum).Scan(
		&withdrawal.ID,
		&withdrawal.UserID,
		&withdrawal.OrderNumber,
		&withdrawal.Sum,
		&withdrawal.ProcessedAt,
	)
	if err != nil {
		return model.Withdrawal{}, fmt.Errorf("insert withdrawal: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return model.Withdrawal{}, fmt.Errorf("commit withdraw: %w", err)
	}
	return withdrawal, nil
}

// ListWithdrawals returns user withdrawals sorted from newest to oldest.
func (s *Store) ListWithdrawals(ctx context.Context, userID int64) ([]model.Withdrawal, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_id, order_number, sum, processed_at
		FROM withdrawals
		WHERE user_id = $1
		ORDER BY processed_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list withdrawals: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var withdrawals []model.Withdrawal
	for rows.Next() {
		var withdrawal model.Withdrawal
		if err := rows.Scan(
			&withdrawal.ID,
			&withdrawal.UserID,
			&withdrawal.OrderNumber,
			&withdrawal.Sum,
			&withdrawal.ProcessedAt,
		); err != nil {
			return nil, err
		}
		withdrawals = append(withdrawals, withdrawal)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return withdrawals, nil
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func balance(ctx context.Context, db queryer, userID int64) (model.Balance, error) {
	var accrued sql.NullFloat64
	var withdrawn sql.NullFloat64
	err := db.QueryRowContext(ctx, `
		SELECT
			(SELECT COALESCE(SUM(accrual), 0) FROM orders WHERE user_id = $1 AND status = $2),
			(SELECT COALESCE(SUM(sum), 0) FROM withdrawals WHERE user_id = $1)
	`, userID, model.OrderStatusProcessed).Scan(&accrued, &withdrawn)
	if err != nil {
		return model.Balance{}, err
	}

	totalAccrued := 0.0
	if accrued.Valid {
		totalAccrued = accrued.Float64
	}
	totalWithdrawn := 0.0
	if withdrawn.Valid {
		totalWithdrawn = withdrawn.Float64
	}

	return model.Balance{
		Current:   totalAccrued - totalWithdrawn,
		Withdrawn: totalWithdrawn,
	}, nil
}

func scanOrders(rows *sql.Rows) ([]model.Order, error) {
	var orders []model.Order
	for rows.Next() {
		var order model.Order
		var accrual sql.NullFloat64
		if err := rows.Scan(&order.Number, &order.UserID, &order.Status, &accrual, &order.UploadedAt); err != nil {
			return nil, err
		}
		if accrual.Valid {
			order.Accrual = &accrual.Float64
		}
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return orders, nil
}

func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505"
}

const schemaSQL = `
CREATE TABLE IF NOT EXISTS users (
	id BIGSERIAL PRIMARY KEY,
	login TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS orders (
	number TEXT PRIMARY KEY,
	user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	status TEXT NOT NULL DEFAULT 'NEW' CHECK (status IN ('NEW', 'PROCESSING', 'INVALID', 'PROCESSED')),
	accrual NUMERIC,
	uploaded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS orders_user_uploaded_at_idx ON orders (user_id, uploaded_at DESC);
CREATE INDEX IF NOT EXISTS orders_status_uploaded_at_idx ON orders (status, uploaded_at);

CREATE TABLE IF NOT EXISTS withdrawals (
	id BIGSERIAL PRIMARY KEY,
	user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	order_number TEXT NOT NULL,
	sum NUMERIC NOT NULL CHECK (sum > 0),
	processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS withdrawals_user_processed_at_idx ON withdrawals (user_id, processed_at DESC);
`
