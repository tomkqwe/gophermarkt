package integration_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"

	"github.com/tomkqwe/gophermarkt/internal/accrual"
	"github.com/tomkqwe/gophermarkt/internal/handler"
	"github.com/tomkqwe/gophermarkt/internal/model"
	"github.com/tomkqwe/gophermarkt/internal/repository"
	"github.com/tomkqwe/gophermarkt/internal/service"
)

const integrationDatabaseEnv = "GOPHERMART_INTEGRATION_DATABASE_URI"

func TestGophermartHTTPAccrualFlow(t *testing.T) {
	ctx := context.Background()
	store := newIntegrationStore(t)

	accrualValue := 120.5
	accrualServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("accrual method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/orders/79927398713" {
			t.Fatalf("accrual path = %q, want order path", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(struct {
			Order   string  `json:"order"`
			Status  string  `json:"status"`
			Accrual float64 `json:"accrual"`
		}{
			Order:   "79927398713",
			Status:  "PROCESSED",
			Accrual: accrualValue,
		}); err != nil {
			t.Fatalf("encode accrual response: %v", err)
		}
	}))
	defer accrualServer.Close()

	tokens := service.NewTokenManager("integration-secret", time.Hour)
	router := handler.NewRouter(
		service.NewAuthService(store, tokens),
		service.NewOrderService(store),
		service.NewWalletService(store),
		tokens,
	)

	registerResponse := serveJSON(t, router, http.MethodPost, "/api/user/register", "", `{"login":"alice","password":"secret"}`)
	if registerResponse.Code != http.StatusOK {
		t.Fatalf("register status = %d, want %d", registerResponse.Code, http.StatusOK)
	}
	authHeader := registerResponse.Header().Get("Authorization")
	if authHeader == "" {
		t.Fatal("register response does not contain Authorization header")
	}

	uploadResponse := serveText(t, router, http.MethodPost, "/api/user/orders", authHeader, "79927398713")
	if uploadResponse.Code != http.StatusAccepted {
		t.Fatalf("upload status = %d, want %d", uploadResponse.Code, http.StatusAccepted)
	}

	worker := accrual.NewWorker(store, accrual.NewClient(accrualServer.URL, accrualServer.Client()), time.Second, 10)
	if err := worker.ProcessOnce(ctx); err != nil {
		t.Fatalf("process accrual: %v", err)
	}

	ordersResponse := serveJSON(t, router, http.MethodGet, "/api/user/orders", authHeader, "")
	if ordersResponse.Code != http.StatusOK {
		t.Fatalf("orders status = %d, want %d", ordersResponse.Code, http.StatusOK)
	}
	var orders []struct {
		Number  string   `json:"number"`
		Status  string   `json:"status"`
		Accrual *float64 `json:"accrual,omitempty"`
	}
	decodeRecorderJSON(t, ordersResponse, &orders)
	if len(orders) != 1 {
		t.Fatalf("orders length = %d, want 1", len(orders))
	}
	if orders[0].Number != "79927398713" || orders[0].Status != string(model.OrderStatusProcessed) {
		t.Fatalf("order = %+v, want processed 79927398713", orders[0])
	}
	if orders[0].Accrual == nil || *orders[0].Accrual != accrualValue {
		t.Fatalf("order accrual = %v, want %v", orders[0].Accrual, accrualValue)
	}

	balanceResponse := serveJSON(t, router, http.MethodGet, "/api/user/balance", authHeader, "")
	if balanceResponse.Code != http.StatusOK {
		t.Fatalf("balance status = %d, want %d", balanceResponse.Code, http.StatusOK)
	}
	var balance struct {
		Current   float64 `json:"current"`
		Withdrawn float64 `json:"withdrawn"`
	}
	decodeRecorderJSON(t, balanceResponse, &balance)
	if balance.Current != 120.5 || balance.Withdrawn != 0 {
		t.Fatalf("balance = %+v, want current 120.5 withdrawn 0", balance)
	}

	withdrawResponse := serveJSON(t, router, http.MethodPost, "/api/user/balance/withdraw", authHeader, `{"order":"12345678903","sum":20.5}`)
	if withdrawResponse.Code != http.StatusOK {
		t.Fatalf("withdraw status = %d, want %d", withdrawResponse.Code, http.StatusOK)
	}

	balanceResponse = serveJSON(t, router, http.MethodGet, "/api/user/balance", authHeader, "")
	if balanceResponse.Code != http.StatusOK {
		t.Fatalf("balance after withdraw status = %d, want %d", balanceResponse.Code, http.StatusOK)
	}
	decodeRecorderJSON(t, balanceResponse, &balance)
	if balance.Current != 100 || balance.Withdrawn != 20.5 {
		t.Fatalf("balance after withdraw = %+v, want current 100 withdrawn 20.5", balance)
	}

	withdrawalsResponse := serveJSON(t, router, http.MethodGet, "/api/user/withdrawals", authHeader, "")
	if withdrawalsResponse.Code != http.StatusOK {
		t.Fatalf("withdrawals status = %d, want %d", withdrawalsResponse.Code, http.StatusOK)
	}
	var withdrawals []struct {
		Order string  `json:"order"`
		Sum   float64 `json:"sum"`
	}
	decodeRecorderJSON(t, withdrawalsResponse, &withdrawals)
	if len(withdrawals) != 1 || withdrawals[0].Order != "12345678903" || withdrawals[0].Sum != 20.5 {
		t.Fatalf("withdrawals = %+v, want one withdrawal", withdrawals)
	}
}

func TestRepositoryIntegrationOrderConflictsAndWithdrawals(t *testing.T) {
	ctx := context.Background()
	store := newIntegrationStore(t)

	alice, err := store.CreateUser(ctx, "alice", []byte("hash"))
	if err != nil {
		t.Fatalf("create alice: %v", err)
	}
	bob, err := store.CreateUser(ctx, "bob", []byte("hash"))
	if err != nil {
		t.Fatalf("create bob: %v", err)
	}
	if _, err := store.CreateUser(ctx, "alice", []byte("hash")); !errors.Is(err, repository.ErrUserExists) {
		t.Fatalf("duplicate user error = %v, want %v", err, repository.ErrUserExists)
	}

	result, err := store.AddOrder(ctx, alice.ID, "79927398713")
	if err != nil {
		t.Fatalf("add order: %v", err)
	}
	if result != repository.AddOrderCreated {
		t.Fatalf("add order result = %d, want created", result)
	}

	result, err = store.AddOrder(ctx, alice.ID, "79927398713")
	if err != nil {
		t.Fatalf("add same order: %v", err)
	}
	if result != repository.AddOrderAlreadyOwned {
		t.Fatalf("same order result = %d, want already owned", result)
	}

	result, err = store.AddOrder(ctx, bob.ID, "79927398713")
	if err != nil {
		t.Fatalf("add another user's order: %v", err)
	}
	if result != repository.AddOrderOwnedByAnotherUser {
		t.Fatalf("another user order result = %d, want owned by another", result)
	}

	pending, err := store.ListPendingOrders(ctx, 10)
	if err != nil {
		t.Fatalf("list pending: %v", err)
	}
	if len(pending) != 1 || pending[0].Number != "79927398713" {
		t.Fatalf("pending orders = %+v, want uploaded order", pending)
	}

	accrualValue := 75.25
	if err := store.UpdateOrderAccrual(ctx, "79927398713", model.OrderStatusProcessed, &accrualValue); err != nil {
		t.Fatalf("update accrual: %v", err)
	}

	balance, err := store.Balance(ctx, alice.ID)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if balance.Current != 75.25 || balance.Withdrawn != 0 {
		t.Fatalf("balance = %+v, want current 75.25 withdrawn 0", balance)
	}

	withdrawal, err := store.Withdraw(ctx, alice.ID, "12345678903", 25.25)
	if err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	if withdrawal.OrderNumber != "12345678903" || withdrawal.Sum != 25.25 {
		t.Fatalf("withdrawal = %+v, want stored withdrawal", withdrawal)
	}

	if _, err := store.Withdraw(ctx, alice.ID, "49927398716", 100); !errors.Is(err, repository.ErrInsufficientFunds) {
		t.Fatalf("overdraft error = %v, want %v", err, repository.ErrInsufficientFunds)
	}

	withdrawals, err := store.ListWithdrawals(ctx, alice.ID)
	if err != nil {
		t.Fatalf("list withdrawals: %v", err)
	}
	if len(withdrawals) != 1 || withdrawals[0].OrderNumber != "12345678903" {
		t.Fatalf("withdrawals = %+v, want one stored withdrawal", withdrawals)
	}

	balance, err = store.Balance(ctx, alice.ID)
	if err != nil {
		t.Fatalf("balance after withdraw: %v", err)
	}
	if balance.Current != 50 || balance.Withdrawn != 25.25 {
		t.Fatalf("balance after withdraw = %+v, want current 50 withdrawn 25.25", balance)
	}
}

func newIntegrationStore(t *testing.T) *repository.Store {
	t.Helper()

	dsn := os.Getenv(integrationDatabaseEnv)
	if dsn == "" {
		t.Skipf("set %s to run integration tests", integrationDatabaseEnv)
	}

	ctx := context.Background()
	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open integration database: %v", err)
	}

	schema := fmt.Sprintf("gophermart_it_%d", time.Now().UnixNano())
	quotedSchema := pq.QuoteIdentifier(schema)
	if _, err := adminDB.ExecContext(ctx, "CREATE SCHEMA "+quotedSchema); err != nil {
		if closeErr := adminDB.Close(); closeErr != nil {
			t.Logf("close integration database after create schema failure: %v", closeErr)
		}
		t.Fatalf("create integration schema: %v", err)
	}

	t.Cleanup(func() {
		if _, err := adminDB.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+quotedSchema+" CASCADE"); err != nil {
			t.Errorf("drop integration schema: %v", err)
		}
		if err := adminDB.Close(); err != nil {
			t.Errorf("close integration database: %v", err)
		}
	})

	store, err := repository.New(ctx, dsnWithSearchPath(t, dsn, schema))
	if err != nil {
		t.Fatalf("create integration store: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close integration store: %v", err)
		}
	})

	return store
}

func dsnWithSearchPath(t *testing.T, dsn string, schema string) string {
	t.Helper()

	if strings.Contains(dsn, "://") {
		parsed, err := url.Parse(dsn)
		if err != nil {
			t.Fatalf("parse integration database url: %v", err)
		}
		query := parsed.Query()
		query.Set("search_path", schema)
		query.Set("application_name", "gophermart_integration_test")
		parsed.RawQuery = query.Encode()
		return parsed.String()
	}

	return strings.TrimSpace(dsn) +
		" search_path=" + schema +
		" application_name=gophermart_integration_test"
}

func serveJSON(t *testing.T, router http.Handler, method string, path string, authHeader string, body string) *httptest.ResponseRecorder {
	t.Helper()

	var requestBody *strings.Reader
	if body == "" {
		requestBody = strings.NewReader("")
	} else {
		requestBody = strings.NewReader(body)
	}

	request := httptest.NewRequest(method, path, requestBody)
	request.Header.Set("Content-Type", "application/json")
	if authHeader != "" {
		request.Header.Set("Authorization", authHeader)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func serveText(t *testing.T, router http.Handler, method string, path string, authHeader string, body string) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "text/plain")
	if authHeader != "" {
		request.Header.Set("Authorization", authHeader)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func decodeRecorderJSON(t *testing.T, recorder *httptest.ResponseRecorder, dst any) {
	t.Helper()

	if err := json.NewDecoder(recorder.Body).Decode(dst); err != nil {
		t.Fatalf("decode response json: %v", err)
	}
}
