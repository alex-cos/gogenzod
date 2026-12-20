// Package money is a dependency of the fixture, held in its own module.
package money

// Currency is an ISO 4217 code.
type Currency string

// Supported currencies.
const (
	EUR Currency = "EUR"
	USD Currency = "USD"
)

// Amount is a sum of money.
type Amount struct {
	Value    int64    `json:"value"`
	Currency Currency `json:"currency"`
}
