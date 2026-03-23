package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"ragchat/internal/domain"
)

type TaskStateRepo struct {
	db *sql.DB
}

func NewTaskStateRepo(db *sql.DB) *TaskStateRepo {
	return &TaskStateRepo{db: db}
}

func (r *TaskStateRepo) Get(ctx context.Context, conversationID string) (domain.TaskState, error) {
	var ts domain.TaskState
	var constraintsJSON, factsJSON, termsJSON sql.NullString

	err := r.db.QueryRowContext(ctx, `
		SELECT conversation_id, goal, constraints_json, facts_json, terms_json, summary, updated_at
		FROM task_states WHERE conversation_id = ?`, conversationID,
	).Scan(&ts.ConversationID, &ts.Goal, &constraintsJSON, &factsJSON, &termsJSON, &ts.Summary, &ts.UpdatedAt)

	if err == sql.ErrNoRows {
		return ts, fmt.Errorf("task state not found for conversation: %s", conversationID)
	}
	if err != nil {
		return ts, err
	}

	if constraintsJSON.Valid {
		json.Unmarshal([]byte(constraintsJSON.String), &ts.Constraints)
	}
	if factsJSON.Valid {
		json.Unmarshal([]byte(factsJSON.String), &ts.Facts)
	}
	if termsJSON.Valid {
		json.Unmarshal([]byte(termsJSON.String), &ts.Terms)
	}

	return ts, nil
}

func (r *TaskStateRepo) Save(ctx context.Context, state domain.TaskState) error {
	constraintsJSON, _ := json.Marshal(state.Constraints)
	factsJSON, _ := json.Marshal(state.Facts)
	termsJSON, _ := json.Marshal(state.Terms)

	_, err := r.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO task_states (conversation_id, goal, constraints_json, facts_json, terms_json, summary, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		state.ConversationID, state.Goal,
		string(constraintsJSON), string(factsJSON), string(termsJSON),
		state.Summary, time.Now().UTC(),
	)
	return err
}

func (r *TaskStateRepo) Delete(ctx context.Context, conversationID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM task_states WHERE conversation_id = ?`, conversationID)
	return err
}
