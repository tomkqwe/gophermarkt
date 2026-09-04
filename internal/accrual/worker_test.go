package accrual

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tomkqwe/gophermarkt/internal/model"
)

func TestWorkerProcessOnceUpdatesOrders(t *testing.T) {
	accrual := 42.5
	repo := &fakeWorkerRepository{
		pending: []model.Order{
			{Number: "registered"},
			{Number: "invalid"},
			{Number: "processed"},
			{Number: "missing"},
		},
	}
	client := &fakeOrderClient{
		responses: map[string]OrderInfo{
			"registered": {Order: "registered", Status: ExternalStatusRegistered},
			"invalid":    {Order: "invalid", Status: ExternalStatusInvalid},
			"processed":  {Order: "processed", Status: ExternalStatusProcessed, Accrual: &accrual},
		},
		errors: map[string]error{
			"missing": ErrNoContent,
		},
	}
	worker := NewWorker(repo, client, time.Second, 10)

	if err := worker.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("ProcessOnce returned error: %v", err)
	}

	if len(repo.updates) != 3 {
		t.Fatalf("updates = %+v, want 3 updates", repo.updates)
	}
	assertUpdate(t, repo.updates[0], "registered", model.OrderStatusProcessing, nil)
	assertUpdate(t, repo.updates[1], "invalid", model.OrderStatusInvalid, nil)
	assertUpdate(t, repo.updates[2], "processed", model.OrderStatusProcessed, &accrual)
}

func TestWorkerProcessOncePausesOnRateLimit(t *testing.T) {
	baseTime := time.Date(2026, 9, 2, 10, 0, 0, 0, time.UTC)
	repo := &fakeWorkerRepository{pending: []model.Order{{Number: "limited"}}}
	client := &fakeOrderClient{
		errors: map[string]error{
			"limited": &RateLimitError{RetryAfter: 3 * time.Second},
		},
	}
	worker := NewWorker(repo, client, time.Second, 10)
	worker.now = func() time.Time { return baseTime }

	if err := worker.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("ProcessOnce returned error: %v", err)
	}
	if got := worker.pauseUntil.Sub(baseTime); got != 3*time.Second {
		t.Fatalf("pause = %s, want 3s", got)
	}

	if err := worker.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("second ProcessOnce returned error: %v", err)
	}
	if repo.listCalls != 1 {
		t.Fatalf("list calls = %d, want 1 while paused", repo.listCalls)
	}
}

func TestWorkerProcessOnceListError(t *testing.T) {
	repo := &fakeWorkerRepository{err: errors.New("db")}
	worker := NewWorker(repo, &fakeOrderClient{}, time.Second, 10)

	if err := worker.ProcessOnce(context.Background()); err == nil {
		t.Fatal("ProcessOnce returned nil error for repository failure")
	}
}

type workerUpdate struct {
	number  string
	status  model.OrderStatus
	accrual *float64
}

type fakeWorkerRepository struct {
	pending   []model.Order
	updates   []workerUpdate
	err       error
	listCalls int
}

func (f *fakeWorkerRepository) ListPendingOrders(_ context.Context, _ int) ([]model.Order, error) {
	f.listCalls++
	return f.pending, f.err
}

func (f *fakeWorkerRepository) UpdateOrderAccrual(_ context.Context, number string, status model.OrderStatus, accrual *float64) error {
	f.updates = append(f.updates, workerUpdate{number: number, status: status, accrual: accrual})
	return f.err
}

type fakeOrderClient struct {
	responses map[string]OrderInfo
	errors    map[string]error
}

func (f *fakeOrderClient) GetOrder(_ context.Context, number string) (OrderInfo, error) {
	if f.errors != nil && f.errors[number] != nil {
		return OrderInfo{}, f.errors[number]
	}
	return f.responses[number], nil
}

func assertUpdate(t *testing.T, got workerUpdate, number string, status model.OrderStatus, accrual *float64) {
	t.Helper()

	if got.number != number || got.status != status {
		t.Fatalf("update = %+v, want number=%s status=%s", got, number, status)
	}
	if accrual == nil {
		if got.accrual != nil {
			t.Fatalf("accrual = %v, want nil", *got.accrual)
		}
		return
	}
	if got.accrual == nil || *got.accrual != *accrual {
		t.Fatalf("accrual = %v, want %v", got.accrual, *accrual)
	}
}
