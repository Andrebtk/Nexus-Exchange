package engine

import "time"

type Order struct {
	Id        string
	Symbol    string
	IsBuy     bool
	Quantity  int
	Price     uint64 // limit price in cents
	TimeStamp time.Time
	UserID    string
	DBOrderID int // Database order ID for PostgreSQL users

	next *Order
	prev *Order
}
