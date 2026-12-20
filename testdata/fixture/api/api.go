// Package api is the fixture analyzed by the tests.
package api

import (
	"encoding/json"
	"time"

	"example.com/fixture/common"
	"example.com/money"
)

// Status is the state of a user.
type Status string

// Known states.
const (
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
)

// Priority is a numeric constant type.
type Priority int

// Known priorities.
const (
	PriorityLow Priority = iota + 1
	PriorityHigh
)

// UserID identifies a user.
type UserID string

// Level is written as a text.
type Level int

// MarshalText implements encoding.TextMarshaler.
func (l Level) MarshalText() ([]byte, error) { return []byte("level"), nil }

// Opaque chooses its own JSON form.
type Opaque struct{ raw string }

// MarshalJSON implements json.Marshaler.
func (o Opaque) MarshalJSON() ([]byte, error) { return []byte(`"` + o.raw + `"`), nil }

// Base is embedded in User.
type Base struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Extra is embedded by pointer in User.
type Extra struct {
	Note string `json:"note"`
}

// User is an account.
//
// Its comment spans several lines.
type User struct {
	Base
	*Extra
	common.Audit

	Name     string                    `json:"name"` // Hides Base.Name.
	Email    string                    `json:"email,omitempty"`
	Age      uint8                     `json:"age"`
	Score    float64                   `json:"score,omitzero"`
	Code     int                       `json:"code,string"`
	Active   bool                      `json:"is-active"`
	Status   Status                    `json:"status"`
	Priority Priority                  `json:"priority"`
	Level    Level                     `json:"level"`
	Manager  *User                     `json:"manager"`
	Friends  []*User                   `json:"friends,omitempty"`
	Balance  money.Amount              `json:"balance"`
	Wallets  map[money.Currency]int    `json:"wallets"`
	ByID     map[UserID]money.Currency `json:"by_id"`
	Counters map[int]string            `json:"counters"`
	Avatar   []byte                    `json:"avatar"`
	Position [2]float64                `json:"position"`
	Timeout  time.Duration             `json:"timeout"`
	Metadata map[string]any            `json:"metadata"`
	Raw      json.RawMessage           `json:"raw"`
	Opaque   Opaque                    `json:"opaque"`
	Address  struct {
		City string `json:"city"`
		Zip  *string
	} `json:"address"`
	Secret   string `json:"-"`
	internal string
}

// Users is a page of users.
type Users = common.Page[User]

// Search is the answer to a search.
type Search struct {
	Results Users            `json:"results"`
	Amounts common.Page[int] `json:"amounts"`
	Tree    Node             `json:"tree"`
	Comment *Comment         `json:"comment"`
	Audits  []common.Audit   `json:"audits"`
}

// Node is a recursive type, through a named slice and a map.
type Node struct {
	Value    string          `json:"value"`
	Children Nodes           `json:"children"`
	Index    map[string]Node `json:"index"`
	Next     *Node           `json:"next,omitempty"`
}

// Nodes is a list of nodes.
type Nodes []*Node

// Comment and Reply reference each other.
type Comment struct {
	Text    string  `json:"text"`
	Replies []Reply `json:"replies"`
}

// Reply answers a Comment.
type Reply struct {
	To *Comment `json:"to"`
}

// Hook has a field which encoding/json cannot encode.
type Hook struct {
	URL      string `json:"url"`
	Callback func() `json:"callback"`
}
