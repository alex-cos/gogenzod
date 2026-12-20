package api

import (
	"encoding/json"
	"time"

	"example.com/fixture/common"
)

// Snapshot writes a flattened form of itself, through an anonymous struct.
type Snapshot struct {
	Audit common.Audit
	Ratio float64 `json:"ratio"`
}

// MarshalJSON implements json.Marshaler.
func (s *Snapshot) MarshalJSON() ([]byte, error) {
	tmp := struct {
		CreatedAt time.Time `json:"createdAt"`
		Epoch     int64     `json:"epoch"`
		Ratio     float64   `json:"ratio"`
	}{
		CreatedAt: s.Audit.CreatedAt,
		Epoch:     s.Audit.CreatedAt.Unix(),
		Ratio:     s.Ratio,
	}
	return json.Marshal(tmp)
}

// Event adds a property to its own fields, through a local type.
type Event struct {
	Name string    `json:"name"`
	At   time.Time `json:"-"`
	Next *Event    `json:"next"`
}

// MarshalJSON implements json.Marshaler.
func (e Event) MarshalJSON() ([]byte, error) {
	type alias Event
	data, err := json.Marshal(&struct {
		*alias
		Epoch int64 `json:"epoch"`
	}{alias: (*alias)(&e), Epoch: e.At.Unix()})
	if err != nil {
		return nil, err
	}
	return data, nil
}

// Envelope gets the method of the type it embeds.
type Envelope struct {
	Event
}

// Report gathers types with a custom MarshalJSON.
type Report struct {
	Snapshots []Snapshot `json:"snapshots"`
	Latest    Event      `json:"latest"`
	Envelope  Envelope   `json:"envelope"`
}
