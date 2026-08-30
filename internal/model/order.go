package model

import "time"

// OrderStatus is the internal processing state of an uploaded order.
type OrderStatus string

const (
	OrderStatusNew        OrderStatus = "NEW"
	OrderStatusProcessing OrderStatus = "PROCESSING"
	OrderStatusInvalid    OrderStatus = "INVALID"
	OrderStatusProcessed  OrderStatus = "PROCESSED"
)

// Order belongs to a user and stores loyalty accrual calculation state.
type Order struct {
	Number     string
	UserID     int64
	Status     OrderStatus
	Accrual    *float64
	UploadedAt time.Time
}
