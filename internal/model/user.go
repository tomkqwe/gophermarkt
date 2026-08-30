package model

import "time"

// User is an application account with a stored password hash.
type User struct {
	ID           int64
	Login        string
	PasswordHash []byte
	CreatedAt    time.Time
}
