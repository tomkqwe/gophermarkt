package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/tomkqwe/gophermarkt/internal/model"
	"github.com/tomkqwe/gophermarkt/internal/repository"
)

// WalletRepository is the storage contract required by WalletService.
type WalletRepository interface {
	Balance(ctx context.Context, userID int64) (model.Balance, error)
	Withdraw(ctx context.Context, userID int64, orderNumber string, sum float64) (model.Withdrawal, error)
	ListWithdrawals(ctx context.Context, userID int64) ([]model.Withdrawal, error)
}

// WalletService handles balance and withdrawal use cases.
type WalletService struct {
	wallet WalletRepository
}

// NewWalletService creates a wallet service.
func NewWalletService(wallet WalletRepository) *WalletService {
	return &WalletService{wallet: wallet}
}

// Balance returns the current user balance.
func (s *WalletService) Balance(ctx context.Context, userID int64) (model.Balance, error) {
	balance, err := s.wallet.Balance(ctx, userID)
	if err != nil {
		return model.Balance{}, fmt.Errorf("get balance: %w", err)
	}
	return balance, nil
}

// Withdraw validates and registers a points withdrawal.
func (s *WalletService) Withdraw(ctx context.Context, userID int64, orderNumber string, sum float64) (model.Withdrawal, error) {
	orderNumber = strings.TrimSpace(orderNumber)
	if orderNumber == "" || !digitsOnly(orderNumber) || !ValidOrderNumber(orderNumber) || sum <= 0 {
		return model.Withdrawal{}, ErrInvalidOrderNumber
	}

	withdrawal, err := s.wallet.Withdraw(ctx, userID, orderNumber, sum)
	if err != nil {
		if errors.Is(err, repository.ErrInsufficientFunds) {
			return model.Withdrawal{}, ErrInsufficientFunds
		}
		return model.Withdrawal{}, fmt.Errorf("withdraw: %w", err)
	}
	return withdrawal, nil
}

// Withdrawals returns all withdrawals made by a user.
func (s *WalletService) Withdrawals(ctx context.Context, userID int64) ([]model.Withdrawal, error) {
	withdrawals, err := s.wallet.ListWithdrawals(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list withdrawals: %w", err)
	}
	return withdrawals, nil
}
