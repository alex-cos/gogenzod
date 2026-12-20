// Package common holds types shared by the fixture API.
package common

import "time"

// Page is a page of results.
type Page[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}

// Audit holds the dates of a record.
type Audit struct {
	CreatedAt time.Time  `json:"created_at"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
}
