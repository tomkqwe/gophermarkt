package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/tomkqwe/gophermarkt/internal/model"
	"github.com/tomkqwe/gophermarkt/internal/repository"
)

// OrderRepository is the storage contract required by OrderService.
type OrderRepository interface {
	AddOrder(ctx context.Context, userID int64, number string) (repository.AddOrderResult, error)
	ListUserOrders(ctx context.Context, userID int64) ([]model.Order, error)
}

// OrderService handles order upload and listing use cases.
type OrderService struct {
	orders OrderRepository
}

// NewOrderService creates an order service.
func NewOrderService(orders OrderRepository) *OrderService {
	return &OrderService{orders: orders}
}

// Upload validates and stores an order number for a user.
func (s *OrderService) Upload(ctx context.Context, userID int64, number string) error {
	number = strings.TrimSpace(number)
	if number == "" || !digitsOnly(number) {
		return ErrInvalidOrderFormat
	}
	if !ValidOrderNumber(number) {
		return ErrInvalidOrderNumber
	}

	result, err := s.orders.AddOrder(ctx, userID, number)
	if err != nil {
		return fmt.Errorf("add order: %w", err)
	}

	switch result {
	case repository.AddOrderCreated:
		return nil
	case repository.AddOrderAlreadyOwned:
		return ErrOrderAlreadyUploadedByUser
	case repository.AddOrderOwnedByAnotherUser:
		return ErrOrderAlreadyUploadedByAnotherUser
	default:
		return fmt.Errorf("unknown add order result: %d", result)
	}
}

// Orders returns all orders uploaded by a user.
func (s *OrderService) Orders(ctx context.Context, userID int64) ([]model.Order, error) {
	orders, err := s.orders.ListUserOrders(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	return orders, nil
}

// ValidOrderNumber checks an order number with the Luhn algorithm.
func ValidOrderNumber(number string) bool {
	number = strings.TrimSpace(number)
	if number == "" || !digitsOnly(number) {
		return false
	}

	sum := 0
	double := false
	for i := len(number) - 1; i >= 0; i-- {
		digit := int(number[i] - '0')
		if double {
			digit *= 2
			if digit > 9 {
				digit -= 9
			}
		}
		sum += digit
		double = !double
	}
	return sum%10 == 0
}

func digitsOnly(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}
