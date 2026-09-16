package model

import "time"

// Balance represents the user's current and already withdrawn loyalty points.
type Balance struct {
	Current   float64
	Withdrawn float64
}

// Withdrawal stores a successful loyalty points spending operation.
type Withdrawal struct {
	ID          int64
	UserID      int64
	OrderNumber string
	Sum         float64
	ProcessedAt time.Time
}
