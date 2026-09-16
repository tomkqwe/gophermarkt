package service

import "errors"

// ErrInvalidInput reports malformed input data.
var ErrInvalidInput = errors.New("invalid input")

// ErrLoginTaken reports a registration attempt with an occupied login.
var ErrLoginTaken = errors.New("login already taken")

// ErrInvalidCredentials reports a failed login attempt.
var ErrInvalidCredentials = errors.New("invalid credentials")

// ErrInvalidOrderFormat reports an order number with a non-text or non-digit format.
var ErrInvalidOrderFormat = errors.New("invalid order format")

// ErrInvalidOrderNumber reports an order number rejected by the Luhn check.
var ErrInvalidOrderNumber = errors.New("invalid order number")

// ErrOrderAlreadyUploadedByUser reports a duplicate upload by the same user.
var ErrOrderAlreadyUploadedByUser = errors.New("order already uploaded by this user")

// ErrOrderAlreadyUploadedByAnotherUser reports a duplicate upload by another user.
var ErrOrderAlreadyUploadedByAnotherUser = errors.New("order already uploaded by another user")

// ErrInsufficientFunds reports a withdrawal request larger than the current balance.
var ErrInsufficientFunds = errors.New("insufficient funds")
