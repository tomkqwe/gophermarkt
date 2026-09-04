package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"

	"github.com/tomkqwe/gophermarkt/internal/model"
)

func TestCreateUser(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	now := time.Date(2026, 9, 2, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery("INSERT INTO users").
		WithArgs("user", "hash").
		WillReturnRows(sqlmock.NewRows([]string{"id", "login", "password_hash", "created_at"}).
			AddRow(1, "user", "hash", now))

	user, err := store.CreateUser(context.Background(), "user", []byte("hash"))
	if err != nil {
		t.Fatalf("CreateUser returned error: %v", err)
	}
	if user.ID != 1 || user.Login != "user" || string(user.PasswordHash) != "hash" {
		t.Fatalf("user = %+v", user)
	}
	assertExpectations(t, mock)
}

func TestCreateUserDuplicate(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	mock.ExpectQuery("INSERT INTO users").
		WithArgs("user", "hash").
		WillReturnError(&pq.Error{Code: "23505"})

	_, err := store.CreateUser(context.Background(), "user", []byte("hash"))
	if !errors.Is(err, ErrUserExists) {
		t.Fatalf("CreateUser error = %v, want %v", err, ErrUserExists)
	}
	assertExpectations(t, mock)
}

func TestUserByLogin(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	now := time.Date(2026, 9, 2, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery("SELECT id, login, password_hash, created_at").
		WithArgs("user").
		WillReturnRows(sqlmock.NewRows([]string{"id", "login", "password_hash", "created_at"}).
			AddRow(1, "user", "hash", now))

	user, err := store.UserByLogin(context.Background(), "user")
	if err != nil {
		t.Fatalf("UserByLogin returned error: %v", err)
	}
	if user.ID != 1 || string(user.PasswordHash) != "hash" {
		t.Fatalf("user = %+v", user)
	}
	assertExpectations(t, mock)
}

func TestUserByLoginNotFound(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	mock.ExpectQuery("SELECT id, login, password_hash, created_at").
		WithArgs("user").
		WillReturnError(sql.ErrNoRows)

	_, err := store.UserByLogin(context.Background(), "user")
	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("UserByLogin error = %v, want %v", err, ErrUserNotFound)
	}
	assertExpectations(t, mock)
}

func TestAddOrderCreated(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	mock.ExpectQuery("INSERT INTO orders").
		WithArgs("79927398713", int64(1), model.OrderStatusNew).
		WillReturnRows(sqlmock.NewRows([]string{"uploaded_at"}).AddRow(time.Now()))

	result, err := store.AddOrder(context.Background(), 1, "79927398713")
	if err != nil {
		t.Fatalf("AddOrder returned error: %v", err)
	}
	if result != AddOrderCreated {
		t.Fatalf("result = %d, want %d", result, AddOrderCreated)
	}
	assertExpectations(t, mock)
}

func TestAddOrderAlreadyOwned(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	now := time.Now()
	mock.ExpectQuery("INSERT INTO orders").
		WithArgs("79927398713", int64(1), model.OrderStatusNew).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("SELECT number, user_id, status, accrual, uploaded_at").
		WithArgs("79927398713").
		WillReturnRows(sqlmock.NewRows([]string{"number", "user_id", "status", "accrual", "uploaded_at"}).
			AddRow("79927398713", int64(1), model.OrderStatusNew, nil, now))

	result, err := store.AddOrder(context.Background(), 1, "79927398713")
	if err != nil {
		t.Fatalf("AddOrder returned error: %v", err)
	}
	if result != AddOrderAlreadyOwned {
		t.Fatalf("result = %d, want %d", result, AddOrderAlreadyOwned)
	}
	assertExpectations(t, mock)
}

func TestAddOrderOwnedByAnotherUser(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	now := time.Now()
	mock.ExpectQuery("INSERT INTO orders").
		WithArgs("79927398713", int64(1), model.OrderStatusNew).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("SELECT number, user_id, status, accrual, uploaded_at").
		WithArgs("79927398713").
		WillReturnRows(sqlmock.NewRows([]string{"number", "user_id", "status", "accrual", "uploaded_at"}).
			AddRow("79927398713", int64(2), model.OrderStatusNew, nil, now))

	result, err := store.AddOrder(context.Background(), 1, "79927398713")
	if err != nil {
		t.Fatalf("AddOrder returned error: %v", err)
	}
	if result != AddOrderOwnedByAnotherUser {
		t.Fatalf("result = %d, want %d", result, AddOrderOwnedByAnotherUser)
	}
	assertExpectations(t, mock)
}

func TestListUserOrders(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	now := time.Now()
	mock.ExpectQuery("SELECT number, user_id, status, accrual, uploaded_at").
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"number", "user_id", "status", "accrual", "uploaded_at"}).
			AddRow("79927398713", int64(1), model.OrderStatusProcessed, 25.5, now).
			AddRow("12345678903", int64(1), model.OrderStatusProcessing, nil, now.Add(-time.Minute)))

	orders, err := store.ListUserOrders(context.Background(), 1)
	if err != nil {
		t.Fatalf("ListUserOrders returned error: %v", err)
	}
	if len(orders) != 2 {
		t.Fatalf("orders length = %d, want 2", len(orders))
	}
	if orders[0].Accrual == nil || *orders[0].Accrual != 25.5 {
		t.Fatalf("first accrual = %v", orders[0].Accrual)
	}
	if orders[1].Accrual != nil {
		t.Fatalf("second accrual = %v, want nil", *orders[1].Accrual)
	}
	assertExpectations(t, mock)
}

func TestListPendingOrdersDefaultLimit(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	now := time.Now()
	mock.ExpectQuery("SELECT number, user_id, status, accrual, uploaded_at").
		WithArgs(model.OrderStatusNew, model.OrderStatusProcessing, 10).
		WillReturnRows(sqlmock.NewRows([]string{"number", "user_id", "status", "accrual", "uploaded_at"}).
			AddRow("79927398713", int64(1), model.OrderStatusNew, nil, now))

	orders, err := store.ListPendingOrders(context.Background(), 0)
	if err != nil {
		t.Fatalf("ListPendingOrders returned error: %v", err)
	}
	if len(orders) != 1 || orders[0].Number != "79927398713" {
		t.Fatalf("orders = %+v", orders)
	}
	assertExpectations(t, mock)
}

func TestUpdateOrderAccrual(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	accrual := 25.5
	mock.ExpectExec("UPDATE orders").
		WithArgs("79927398713", model.OrderStatusProcessed, &accrual).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := store.UpdateOrderAccrual(context.Background(), "79927398713", model.OrderStatusProcessed, &accrual); err != nil {
		t.Fatalf("UpdateOrderAccrual returned error: %v", err)
	}
	assertExpectations(t, mock)
}

func TestBalance(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	mock.ExpectQuery("SELECT").
		WithArgs(int64(1), model.OrderStatusProcessed).
		WillReturnRows(sqlmock.NewRows([]string{"accrued", "withdrawn"}).AddRow(100.5, 25.25))

	balance, err := store.Balance(context.Background(), 1)
	if err != nil {
		t.Fatalf("Balance returned error: %v", err)
	}
	if balance.Current != 75.25 || balance.Withdrawn != 25.25 {
		t.Fatalf("balance = %+v", balance)
	}
	assertExpectations(t, mock)
}

func TestWithdraw(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	now := time.Now()
	mock.ExpectBegin()
	mock.ExpectExec("SELECT pg_advisory_xact_lock").WithArgs(int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT").
		WithArgs(int64(1), model.OrderStatusProcessed).
		WillReturnRows(sqlmock.NewRows([]string{"accrued", "withdrawn"}).AddRow(100.0, 20.0))
	mock.ExpectQuery("INSERT INTO withdrawals").
		WithArgs(int64(1), "79927398713", 50.0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "order_number", "sum", "processed_at"}).
			AddRow(1, int64(1), "79927398713", 50.0, now))
	mock.ExpectCommit()

	withdrawal, err := store.Withdraw(context.Background(), 1, "79927398713", 50)
	if err != nil {
		t.Fatalf("Withdraw returned error: %v", err)
	}
	if withdrawal.ID != 1 || withdrawal.Sum != 50 {
		t.Fatalf("withdrawal = %+v", withdrawal)
	}
	assertExpectations(t, mock)
}

func TestWithdrawInsufficientFunds(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	mock.ExpectBegin()
	mock.ExpectExec("SELECT pg_advisory_xact_lock").WithArgs(int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT").
		WithArgs(int64(1), model.OrderStatusProcessed).
		WillReturnRows(sqlmock.NewRows([]string{"accrued", "withdrawn"}).AddRow(40.0, 0.0))
	mock.ExpectRollback()

	_, err := store.Withdraw(context.Background(), 1, "79927398713", 50)
	if !errors.Is(err, ErrInsufficientFunds) {
		t.Fatalf("Withdraw error = %v, want %v", err, ErrInsufficientFunds)
	}
	assertExpectations(t, mock)
}

func TestListWithdrawals(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	now := time.Now()
	mock.ExpectQuery("SELECT id, user_id, order_number, sum, processed_at").
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "order_number", "sum", "processed_at"}).
			AddRow(1, int64(1), "79927398713", 50.0, now))

	withdrawals, err := store.ListWithdrawals(context.Background(), 1)
	if err != nil {
		t.Fatalf("ListWithdrawals returned error: %v", err)
	}
	if len(withdrawals) != 1 || withdrawals[0].OrderNumber != "79927398713" {
		t.Fatalf("withdrawals = %+v", withdrawals)
	}
	assertExpectations(t, mock)
}

func TestMigrate(t *testing.T) {
	store, mock, closeStore := newMockStore(t)
	defer closeStore()

	mock.ExpectExec("CREATE TABLE IF NOT EXISTS users").WillReturnResult(sqlmock.NewResult(0, 0))

	if err := store.Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate returned error: %v", err)
	}
	assertExpectations(t, mock)
}

func newMockStore(t *testing.T) (*Store, sqlmock.Sqlmock, func()) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	return NewWithDB(db), mock, func() {
		_ = db.Close()
	}
}

func assertExpectations(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}
