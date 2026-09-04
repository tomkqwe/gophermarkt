package service

import (
	"context"
	"errors"
	"testing"

	"github.com/tomkqwe/gophermarkt/internal/model"
	"github.com/tomkqwe/gophermarkt/internal/repository"
)

func TestValidOrderNumber(t *testing.T) {
	tests := []struct {
		name   string
		number string
		want   bool
	}{
		{name: "classic valid", number: "79927398713", want: true},
		{name: "spec valid", number: "12345678903", want: true},
		{name: "invalid checksum", number: "79927398714", want: false},
		{name: "non digit", number: "7992739871x", want: false},
		{name: "empty", number: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidOrderNumber(tt.number); got != tt.want {
				t.Fatalf("ValidOrderNumber(%q) = %v, want %v", tt.number, got, tt.want)
			}
		})
	}
}

func TestOrderServiceUpload(t *testing.T) {
	tests := []struct {
		name       string
		number     string
		result     repository.AddOrderResult
		repoErr    error
		wantErr    error
		wantCalled bool
	}{
		{name: "created", number: "79927398713", result: repository.AddOrderCreated, wantCalled: true},
		{name: "already owned", number: "79927398713", result: repository.AddOrderAlreadyOwned, wantErr: ErrOrderAlreadyUploadedByUser, wantCalled: true},
		{name: "owned by another user", number: "79927398713", result: repository.AddOrderOwnedByAnotherUser, wantErr: ErrOrderAlreadyUploadedByAnotherUser, wantCalled: true},
		{name: "bad format", number: "abc", wantErr: ErrInvalidOrderFormat},
		{name: "bad luhn", number: "79927398714", wantErr: ErrInvalidOrderNumber},
		{name: "repo error", number: "79927398713", repoErr: errors.New("db down"), wantCalled: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeOrderRepository{result: tt.result, err: tt.repoErr}
			svc := NewOrderService(repo)

			err := svc.Upload(context.Background(), 10, tt.number)
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("Upload error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && tt.repoErr == nil && err != nil {
				t.Fatalf("Upload returned unexpected error: %v", err)
			}
			if repo.called != tt.wantCalled {
				t.Fatalf("repo called = %v, want %v", repo.called, tt.wantCalled)
			}
		})
	}
}

func TestOrderServiceOrders(t *testing.T) {
	want := []model.Order{{Number: "79927398713", UserID: 10, Status: model.OrderStatusNew}}
	repo := &fakeOrderRepository{orders: want}
	svc := NewOrderService(repo)

	got, err := svc.Orders(context.Background(), 10)
	if err != nil {
		t.Fatalf("Orders returned error: %v", err)
	}
	if len(got) != 1 || got[0].Number != want[0].Number {
		t.Fatalf("Orders = %+v, want %+v", got, want)
	}
}

type fakeOrderRepository struct {
	result repository.AddOrderResult
	err    error
	orders []model.Order
	called bool
}

func (f *fakeOrderRepository) AddOrder(_ context.Context, _ int64, _ string) (repository.AddOrderResult, error) {
	f.called = true
	return f.result, f.err
}

func (f *fakeOrderRepository) ListUserOrders(_ context.Context, _ int64) ([]model.Order, error) {
	return f.orders, f.err
}
