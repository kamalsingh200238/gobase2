// Package events handles registering events using asynq
package events

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type EventType string

type Event struct {
	ID        uuid.UUID       `json:"id"`
	Type      EventType       `json:"type"`
	Data      json.RawMessage `json:"data"`
	CreatedAt time.Time       `json:"created_at"`
}
