package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/tomkqwe/gophermarkt/internal/middleware"
	"github.com/tomkqwe/gophermarkt/internal/model"
	"github.com/tomkqwe/gophermarkt/internal/service"
)

const maxRequestBodySize = 1 << 20

// Server contains all HTTP handlers for the Gophermart API.
type Server struct {
	auth   *service.AuthService
	orders *service.OrderService
	wallet *service.WalletService
	tokens *service.TokenManager
}

// NewRouter creates an HTTP router with all public and protected API routes.
func NewRouter(
	authService *service.AuthService,
	orderService *service.OrderService,
	walletService *service.WalletService,
	tokens *service.TokenManager,
) http.Handler {
	server := &Server{
		auth:   authService,
		orders: orderService,
		wallet: walletService,
		tokens: tokens,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/user/register", server.Register)
	mux.HandleFunc("POST /api/user/login", server.Login)
	mux.Handle("POST /api/user/orders", server.protected(http.HandlerFunc(server.UploadOrder)))
	mux.Handle("GET /api/user/orders", server.protected(http.HandlerFunc(server.ListOrders)))
	mux.Handle("GET /api/user/balance", server.protected(http.HandlerFunc(server.Balance)))
	mux.Handle("POST /api/user/balance/withdraw", server.protected(http.HandlerFunc(server.Withdraw)))
	mux.Handle("GET /api/user/withdrawals", server.protected(http.HandlerFunc(server.Withdrawals)))
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("pong"))
	})

	return middleware.Compress(mux)
}

// Register handles POST /api/user/register.
func (s *Server) Register(w http.ResponseWriter, r *http.Request) {
	var request credentialsRequest
	if err := decodeJSON(w, r, &request); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	token, err := s.auth.Register(r.Context(), request.Login, request.Password)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidInput):
			w.WriteHeader(http.StatusBadRequest)
		case errors.Is(err, service.ErrLoginTaken):
			w.WriteHeader(http.StatusConflict)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
		return
	}

	setAuthToken(w, token)
	w.WriteHeader(http.StatusOK)
}

// Login handles POST /api/user/login.
func (s *Server) Login(w http.ResponseWriter, r *http.Request) {
	var request credentialsRequest
	if err := decodeJSON(w, r, &request); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	token, err := s.auth.Login(r.Context(), request.Login, request.Password)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidInput):
			w.WriteHeader(http.StatusBadRequest)
		case errors.Is(err, service.ErrInvalidCredentials):
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
		return
	}

	setAuthToken(w, token)
	w.WriteHeader(http.StatusOK)
}

// UploadOrder handles POST /api/user/orders.
func (s *Server) UploadOrder(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBodySize))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	err = s.orders.Upload(r.Context(), userID, string(body))
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidOrderFormat):
			w.WriteHeader(http.StatusBadRequest)
		case errors.Is(err, service.ErrInvalidOrderNumber):
			w.WriteHeader(http.StatusUnprocessableEntity)
		case errors.Is(err, service.ErrOrderAlreadyUploadedByUser):
			w.WriteHeader(http.StatusOK)
		case errors.Is(err, service.ErrOrderAlreadyUploadedByAnotherUser):
			w.WriteHeader(http.StatusConflict)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
		return
	}

	w.WriteHeader(http.StatusAccepted)
}

// ListOrders handles GET /api/user/orders.
func (s *Server) ListOrders(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	orders, err := s.orders.Orders(r.Context(), userID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if len(orders) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	response := make([]orderResponse, 0, len(orders))
	for _, order := range orders {
		response = append(response, orderResponse{
			Number:     order.Number,
			Status:     order.Status,
			Accrual:    order.Accrual,
			UploadedAt: order.UploadedAt.Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, response)
}

// Balance handles GET /api/user/balance.
func (s *Server) Balance(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	balance, err := s.wallet.Balance(r.Context(), userID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, balanceResponse{
		Current:   balance.Current,
		Withdrawn: balance.Withdrawn,
	})
}

// Withdraw handles POST /api/user/balance/withdraw.
func (s *Server) Withdraw(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var request withdrawRequest
	if err := decodeJSON(w, r, &request); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if _, err := s.wallet.Withdraw(r.Context(), userID, request.Order, request.Sum); err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidOrderNumber):
			w.WriteHeader(http.StatusUnprocessableEntity)
		case errors.Is(err, service.ErrInsufficientFunds):
			w.WriteHeader(http.StatusPaymentRequired)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
		return
	}

	w.WriteHeader(http.StatusOK)
}

// Withdrawals handles GET /api/user/withdrawals.
func (s *Server) Withdrawals(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	withdrawals, err := s.wallet.Withdrawals(r.Context(), userID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if len(withdrawals) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	response := make([]withdrawalResponse, 0, len(withdrawals))
	for _, withdrawal := range withdrawals {
		response = append(response, withdrawalResponse{
			Order:       withdrawal.OrderNumber,
			Sum:         withdrawal.Sum,
			ProcessedAt: withdrawal.ProcessedAt.Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) protected(next http.Handler) http.Handler {
	return middleware.RequireAuth(s.tokens, next)
}

type credentialsRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

type withdrawRequest struct {
	Order string  `json:"order"`
	Sum   float64 `json:"sum"`
}

type orderResponse struct {
	Number     string            `json:"number"`
	Status     model.OrderStatus `json:"status"`
	Accrual    *float64          `json:"accrual,omitempty"`
	UploadedAt string            `json:"uploaded_at"`
}

type balanceResponse struct {
	Current   float64 `json:"current"`
	Withdrawn float64 `json:"withdrawn"`
}

type withdrawalResponse struct {
	Order       string  `json:"order"`
	Sum         float64 `json:"sum"`
	ProcessedAt string  `json:"processed_at"`
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	body := http.MaxBytesReader(w, r.Body, maxRequestBodySize)
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return errors.New("request body contains multiple json values")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		return
	}
}

func setAuthToken(w http.ResponseWriter, token string) {
	w.Header().Set("Authorization", "Bearer "+token)
	for _, name := range []string{"Authorization", "auth_token"} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
	}
}
