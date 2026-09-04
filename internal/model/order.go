package model

import "time"

// OrderStatus is the internal processing state of an uploaded order.
type OrderStatus string

const (
	// OrderStatusNew means the order has been uploaded but not processed yet.
	OrderStatusNew OrderStatus = "NEW"
	// OrderStatusProcessing means the order is being checked by the accrual system.
	OrderStatusProcessing OrderStatus = "PROCESSING"
	// OrderStatusInvalid means the accrual system rejected the order permanently.
	OrderStatusInvalid OrderStatus = "INVALID"
	// OrderStatusProcessed means the accrual system finished the calculation.
	OrderStatusProcessed OrderStatus = "PROCESSED"
)

// Order belongs to a user and stores loyalty accrual calculation state.
type Order struct {
	Number     string
	UserID     int64
	Status     OrderStatus
	Accrual    *float64
	UploadedAt time.Time
}
