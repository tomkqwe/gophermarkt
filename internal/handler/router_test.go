package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tomkqwe/gophermarkt/internal/model"
	"github.com/tomkqwe/gophermarkt/internal/repository"
	"github.com/tomkqwe/gophermarkt/internal/service"
)

func TestRegisterSetsAuth(t *testing.T) {
	repo := &fakeRepository{createdUser: model.User{ID: 1, Login: "user"}}
	tokens := service.NewTokenManager("secret", time.Hour)
	router := newTestRouter(repo, tokens)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/user/register", bytes.NewBufferString(`{"login":"user","password":"pass"}`))
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if recorder.Header().Get("Authorization") == "" {
		t.Fatal("Authorization response header is empty")
	}
	if len(recorder.Result().Cookies()) == 0 {
		t.Fatal("auth cookies were not set")
	}
}

func TestRegisterDuplicateLogin(t *testing.T) {
	repo := &fakeRepository{createUserErr: repository.ErrUserExists}
	router := newTestRouter(repo, service.NewTokenManager("secret", time.Hour))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/user/register", bytes.NewBufferString(`{"login":"user","password":"pass"}`))
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusConflict)
	}
}

func TestLoginInvalidCredentials(t *testing.T) {
	repo := &fakeRepository{findUserErr: repository.ErrUserNotFound}
	router := newTestRouter(repo, service.NewTokenManager("secret", time.Hour))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/user/login", bytes.NewBufferString(`{"login":"user","password":"pass"}`))
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
}

func TestUploadOrderStatuses(t *testing.T) {
	tests := []struct {
		name      string
		token     bool
		body      string
		result    repository.AddOrderResult
		wantCode  int
		wantCalls int
	}{
		{name: "unauthorized", body: "79927398713", wantCode: http.StatusUnauthorized},
		{name: "accepted", token: true, body: "79927398713", result: repository.AddOrderCreated, wantCode: http.StatusAccepted, wantCalls: 1},
		{name: "same user duplicate", token: true, body: "79927398713", result: repository.AddOrderAlreadyOwned, wantCode: http.StatusOK, wantCalls: 1},
		{name: "another user duplicate", token: true, body: "79927398713", result: repository.AddOrderOwnedByAnotherUser, wantCode: http.StatusConflict, wantCalls: 1},
		{name: "bad format", token: true, body: "abc", wantCode: http.StatusBadRequest},
		{name: "bad luhn", token: true, body: "79927398714", wantCode: http.StatusUnprocessableEntity},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{addOrderResult: tt.result}
			tokens := service.NewTokenManager("secret", time.Hour)
			router := newTestRouter(repo, tokens)

			request := httptest.NewRequest(http.MethodPost, "/api/user/orders", bytes.NewBufferString(tt.body))
			if tt.token {
				addAuth(t, request, tokens, 5)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d", recorder.Code, tt.wantCode)
			}
			if repo.addOrderCalls != tt.wantCalls {
				t.Fatalf("add order calls = %d, want %d", repo.addOrderCalls, tt.wantCalls)
			}
		})
	}
}

func TestListOrders(t *testing.T) {
	accrual := 500.5
	uploadedAt := time.Date(2026, 9, 2, 10, 30, 0, 0, time.UTC)
	repo := &fakeRepository{
		orders: []model.Order{{
			Number:     "79927398713",
			UserID:     5,
			Status:     model.OrderStatusProcessed,
			Accrual:    &accrual,
			UploadedAt: uploadedAt,
		}},
	}
	tokens := service.NewTokenManager("secret", time.Hour)
	router := newTestRouter(repo, tokens)

	request := httptest.NewRequest(http.MethodGet, "/api/user/orders", nil)
	addAuth(t, request, tokens, 5)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response []orderResponse
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response) != 1 || response[0].Number != "79927398713" || response[0].UploadedAt != uploadedAt.Format(time.RFC3339) {
		t.Fatalf("response = %+v", response)
	}
	if response[0].Accrual == nil || *response[0].Accrual != accrual {
		t.Fatalf("accrual = %v, want %v", response[0].Accrual, accrual)
	}
}

func TestListOrdersNoContent(t *testing.T) {
	tokens := service.NewTokenManager("secret", time.Hour)
	router := newTestRouter(&fakeRepository{}, tokens)

	request := httptest.NewRequest(http.MethodGet, "/api/user/orders", nil)
	addAuth(t, request, tokens, 5)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNoContent)
	}
}

func TestBalance(t *testing.T) {
	repo := &fakeRepository{balance: model.Balance{Current: 500.5, Withdrawn: 42}}
	tokens := service.NewTokenManager("secret", time.Hour)
	router := newTestRouter(repo, tokens)

	request := httptest.NewRequest(http.MethodGet, "/api/user/balance", nil)
	addAuth(t, request, tokens, 5)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response balanceResponse
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Current != 500.5 || response.Withdrawn != 42 {
		t.Fatalf("response = %+v", response)
	}
}

func TestWithdrawStatuses(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		err      error
		wantCode int
	}{
		{name: "success", body: `{"order":"79927398713","sum":50}`, wantCode: http.StatusOK},
		{name: "bad json", body: `not-json`, wantCode: http.StatusBadRequest},
		{name: "bad order", body: `{"order":"79927398714","sum":50}`, wantCode: http.StatusUnprocessableEntity},
		{name: "insufficient", body: `{"order":"79927398713","sum":50}`, err: repository.ErrInsufficientFunds, wantCode: http.StatusPaymentRequired},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{withdrawErr: tt.err}
			tokens := service.NewTokenManager("secret", time.Hour)
			router := newTestRouter(repo, tokens)

			request := httptest.NewRequest(http.MethodPost, "/api/user/balance/withdraw", bytes.NewBufferString(tt.body))
			addAuth(t, request, tokens, 5)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d", recorder.Code, tt.wantCode)
			}
		})
	}
}

func TestWithdrawals(t *testing.T) {
	processedAt := time.Date(2026, 9, 2, 10, 30, 0, 0, time.UTC)
	repo := &fakeRepository{
		withdrawals: []model.Withdrawal{{
			ID:          1,
			UserID:      5,
			OrderNumber: "79927398713",
			Sum:         50,
			ProcessedAt: processedAt,
		}},
	}
	tokens := service.NewTokenManager("secret", time.Hour)
	router := newTestRouter(repo, tokens)

	request := httptest.NewRequest(http.MethodGet, "/api/user/withdrawals", nil)
	addAuth(t, request, tokens, 5)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response []withdrawalResponse
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response) != 1 || response[0].Order != "79927398713" || response[0].ProcessedAt != processedAt.Format(time.RFC3339) {
		t.Fatalf("response = %+v", response)
	}
}

func TestWithdrawalsNoContent(t *testing.T) {
	tokens := service.NewTokenManager("secret", time.Hour)
	router := newTestRouter(&fakeRepository{}, tokens)

	request := httptest.NewRequest(http.MethodGet, "/api/user/withdrawals", nil)
	addAuth(t, request, tokens, 5)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNoContent)
	}
}

func newTestRouter(repo *fakeRepository, tokens *service.TokenManager) http.Handler {
	return NewRouter(
		service.NewAuthService(repo, tokens),
		service.NewOrderService(repo),
		service.NewWalletService(repo),
		tokens,
	)
}

func addAuth(t *testing.T, request *http.Request, tokens *service.TokenManager, userID int64) {
	t.Helper()

	token, err := tokens.Issue(userID)
	if err != nil {
		t.Fatalf("Issue token: %v", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
}

type fakeRepository struct {
	createdUser    model.User
	foundUser      model.User
	createUserErr  error
	findUserErr    error
	addOrderResult repository.AddOrderResult
	addOrderCalls  int
	orders         []model.Order
	balance        model.Balance
	withdrawErr    error
	withdrawals    []model.Withdrawal
}

func (f *fakeRepository) CreateUser(_ context.Context, _ string, passwordHash []byte) (model.User, error) {
	if f.createUserErr != nil {
		return model.User{}, f.createUserErr
	}
	user := f.createdUser
	if user.ID == 0 {
		user.ID = 1
	}
	user.PasswordHash = passwordHash
	return user, nil
}

func (f *fakeRepository) UserByLogin(_ context.Context, _ string) (model.User, error) {
	if f.findUserErr != nil {
		return model.User{}, f.findUserErr
	}
	return f.foundUser, nil
}

func (f *fakeRepository) AddOrder(_ context.Context, _ int64, _ string) (repository.AddOrderResult, error) {
	f.addOrderCalls++
	return f.addOrderResult, nil
}

func (f *fakeRepository) ListUserOrders(_ context.Context, _ int64) ([]model.Order, error) {
	return f.orders, nil
}

func (f *fakeRepository) Balance(_ context.Context, _ int64) (model.Balance, error) {
	return f.balance, nil
}

func (f *fakeRepository) Withdraw(_ context.Context, userID int64, orderNumber string, sum float64) (model.Withdrawal, error) {
	if f.withdrawErr != nil {
		return model.Withdrawal{}, f.withdrawErr
	}
	return model.Withdrawal{ID: 1, UserID: userID, OrderNumber: orderNumber, Sum: sum, ProcessedAt: time.Now()}, nil
}

func (f *fakeRepository) ListWithdrawals(_ context.Context, _ int64) ([]model.Withdrawal, error) {
	return f.withdrawals, nil
}
