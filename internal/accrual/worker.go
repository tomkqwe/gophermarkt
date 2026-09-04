package accrual

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/tomkqwe/gophermarkt/internal/model"
)

const (
	defaultWorkerInterval = 2 * time.Second
	defaultBatchSize      = 10
)

// Repository is the persistence contract required by Worker.
type Repository interface {
	ListPendingOrders(ctx context.Context, limit int) ([]model.Order, error)
	UpdateOrderAccrual(ctx context.Context, number string, status model.OrderStatus, accrual *float64) error
}

// OrderClient is the external accrual-system contract required by Worker.
type OrderClient interface {
	GetOrder(ctx context.Context, number string) (OrderInfo, error)
}

// Worker periodically polls the accrual system for unfinished orders.
type Worker struct {
	repo       Repository
	client     OrderClient
	interval   time.Duration
	batchSize  int
	pauseUntil time.Time
	now        func() time.Time
}

// NewWorker creates an accrual worker.
func NewWorker(repo Repository, client OrderClient, interval time.Duration, batchSize int) *Worker {
	if interval <= 0 {
		interval = defaultWorkerInterval
	}
	if batchSize <= 0 {
		batchSize = defaultBatchSize
	}
	return &Worker{
		repo:      repo,
		client:    client,
		interval:  interval,
		batchSize: batchSize,
		now:       time.Now,
	}
}

// Run starts the polling loop until the context is cancelled.
func (w *Worker) Run(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if err := w.ProcessOnce(ctx); err != nil {
				log.Printf("process accrual batch: %v", err)
			}

			delay := w.interval
			if pause := time.Until(w.pauseUntil); pause > delay {
				delay = pause
			}
			timer.Reset(delay)
		}
	}
}

// ProcessOnce processes a single batch of pending orders.
func (w *Worker) ProcessOnce(ctx context.Context) error {
	if wait := w.pauseUntil.Sub(w.now()); wait > 0 {
		return nil
	}

	orders, err := w.repo.ListPendingOrders(ctx, w.batchSize)
	if err != nil {
		return fmt.Errorf("list pending orders: %w", err)
	}

	for _, order := range orders {
		info, err := w.client.GetOrder(ctx, order.Number)
		if err != nil {
			var rateLimit *RateLimitError
			switch {
			case errors.As(err, &rateLimit):
				w.pauseUntil = w.now().Add(rateLimit.RetryAfter)
				return nil
			case errors.Is(err, ErrNoContent):
				continue
			default:
				log.Printf("get accrual for order %s: %v", order.Number, err)
				continue
			}
		}

		if err := w.updateOrder(ctx, order.Number, info); err != nil {
			return err
		}
	}

	return nil
}

func (w *Worker) updateOrder(ctx context.Context, number string, info OrderInfo) error {
	switch info.Status {
	case ExternalStatusRegistered, ExternalStatusProcessing:
		return w.repo.UpdateOrderAccrual(ctx, number, model.OrderStatusProcessing, nil)
	case ExternalStatusInvalid:
		return w.repo.UpdateOrderAccrual(ctx, number, model.OrderStatusInvalid, nil)
	case ExternalStatusProcessed:
		return w.repo.UpdateOrderAccrual(ctx, number, model.OrderStatusProcessed, info.Accrual)
	default:
		return nil
	}
}
