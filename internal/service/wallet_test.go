package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tomkqwe/gophermarkt/internal/model"
	"github.com/tomkqwe/gophermarkt/internal/repository"
)

func TestWalletServiceBalance(t *testing.T) {
	want := model.Balance{Current: 100.5, Withdrawn: 20}
	repo := &fakeWalletRepository{balance: want}
	svc := NewWalletService(repo)

	got, err := svc.Balance(context.Background(), 1)
	if err != nil {
		t.Fatalf("Balance returned error: %v", err)
	}
	if got != want {
		t.Fatalf("Balance = %+v, want %+v", got, want)
	}
}

func TestWalletServiceWithdraw(t *testing.T) {
	want := model.Withdrawal{
		ID:          1,
		UserID:      10,
		OrderNumber: "79927398713",
		Sum:         50,
		ProcessedAt: time.Now(),
	}
	repo := &fakeWalletRepository{withdrawal: want}
	svc := NewWalletService(repo)

	got, err := svc.Withdraw(context.Background(), 10, "79927398713", 50)
	if err != nil {
		t.Fatalf("Withdraw returned error: %v", err)
	}
	if got.ID != want.ID || got.OrderNumber != want.OrderNumber {
		t.Fatalf("Withdraw = %+v, want %+v", got, want)
	}
}

func TestWalletServiceWithdrawErrors(t *testing.T) {
	tests := []struct {
		name    string
		order   string
		sum     float64
		repoErr error
		wantErr error
	}{
		{name: "bad number", order: "abc", sum: 10, wantErr: ErrInvalidOrderNumber},
		{name: "bad luhn", order: "79927398714", sum: 10, wantErr: ErrInvalidOrderNumber},
		{name: "bad sum", order: "79927398713", sum: 0, wantErr: ErrInvalidOrderNumber},
		{name: "insufficient", order: "79927398713", sum: 10, repoErr: repository.ErrInsufficientFunds, wantErr: ErrInsufficientFunds},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeWalletRepository{err: tt.repoErr}
			svc := NewWalletService(repo)

			_, err := svc.Withdraw(context.Background(), 10, tt.order, tt.sum)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Withdraw error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestWalletServiceWithdrawals(t *testing.T) {
	want := []model.Withdrawal{{ID: 1, OrderNumber: "79927398713", Sum: 50}}
	repo := &fakeWalletRepository{withdrawals: want}
	svc := NewWalletService(repo)

	got, err := svc.Withdrawals(context.Background(), 10)
	if err != nil {
		t.Fatalf("Withdrawals returned error: %v", err)
	}
	if len(got) != 1 || got[0].OrderNumber != want[0].OrderNumber {
		t.Fatalf("Withdrawals = %+v, want %+v", got, want)
	}
}

type fakeWalletRepository struct {
	balance     model.Balance
	withdrawal  model.Withdrawal
	withdrawals []model.Withdrawal
	err         error
}

func (f *fakeWalletRepository) Balance(_ context.Context, _ int64) (model.Balance, error) {
	return f.balance, f.err
}

func (f *fakeWalletRepository) Withdraw(_ context.Context, _ int64, _ string, _ float64) (model.Withdrawal, error) {
	return f.withdrawal, f.err
}

func (f *fakeWalletRepository) ListWithdrawals(_ context.Context, _ int64) ([]model.Withdrawal, error) {
	return f.withdrawals, f.err
}
