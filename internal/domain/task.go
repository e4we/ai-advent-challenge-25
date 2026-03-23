package domain

import "time"

type TaskState struct {
	ConversationID string            `json:"conversation_id"`
	Goal           string            `json:"goal"`
	Constraints    []Constraint      `json:"constraints,omitempty"`
	Facts          []Fact            `json:"facts,omitempty"`
	Terms          map[string]string `json:"terms,omitempty"`
	Summary        string            `json:"summary"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

type Constraint struct {
	Text      string    `json:"text"`
	Source    string     `json:"source"` // "user" or "inferred"
	MessageID string    `json:"message_id"`
	CreatedAt time.Time `json:"created_at"`
}

type Fact struct {
	Text      string    `json:"text"`
	Category  string    `json:"category"` // "requirement", "decision", "clarification"
	MessageID string    `json:"message_id"`
	CreatedAt time.Time `json:"created_at"`
}
