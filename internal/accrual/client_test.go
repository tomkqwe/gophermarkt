package accrual

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientGetOrderOK(t *testing.T) {
	accrual := 42.5
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/orders/79927398713" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(orderResponse{
			Order:   "79927398713",
			Status:  ExternalStatusProcessed,
			Accrual: &accrual,
		}); err != nil {
			t.Fatalf("encode response: %v", err)
		}
	}))
	defer server.Close()

	client := NewClient(server.URL, server.Client())
	got, err := client.GetOrder(context.Background(), "79927398713")
	if err != nil {
		t.Fatalf("GetOrder returned error: %v", err)
	}
	if got.Order != "79927398713" || got.Status != ExternalStatusProcessed {
		t.Fatalf("GetOrder = %+v", got)
	}
	if got.Accrual == nil || *got.Accrual != accrual {
		t.Fatalf("Accrual = %v, want %v", got.Accrual, accrual)
	}
}

func TestClientGetOrderNoContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := NewClient(server.URL, server.Client())
	_, err := client.GetOrder(context.Background(), "79927398713")
	if !errors.Is(err, ErrNoContent) {
		t.Fatalf("GetOrder error = %v, want %v", err, ErrNoContent)
	}
}

func TestClientGetOrderRateLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	client := NewClient(server.URL, server.Client())
	_, err := client.GetOrder(context.Background(), "79927398713")

	var rateLimit *RateLimitError
	if !errors.As(err, &rateLimit) {
		t.Fatalf("GetOrder error = %v, want RateLimitError", err)
	}
	if rateLimit.RetryAfter != 2*time.Second {
		t.Fatalf("RetryAfter = %s, want 2s", rateLimit.RetryAfter)
	}
}

func TestClientGetOrderUnexpectedStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := NewClient(server.URL, server.Client())
	if _, err := client.GetOrder(context.Background(), "79927398713"); err == nil {
		t.Fatal("GetOrder returned nil error for unexpected status")
	}
}

func TestParseRetryAfterHTTPDate(t *testing.T) {
	when := time.Now().Add(2 * time.Second).UTC().Format(http.TimeFormat)
	if got := parseRetryAfter(when); got <= 0 {
		t.Fatalf("parseRetryAfter = %s, want positive duration", got)
	}
}
