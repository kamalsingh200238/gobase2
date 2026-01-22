// Package event handles registering events using asynq
package event

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type EventType string

const (
	UserRegisteredEvent     EventType = "user:registered"
	UserForgotPasswordEvent EventType = "user:forgotPassword"
)

type Event struct {
	ID        uuid.UUID       `json:"id"`
	Type      EventType       `json:"type"`
	Data      json.RawMessage `json:"data"`
	CreatedAt time.Time       `json:"created_at"`
}
