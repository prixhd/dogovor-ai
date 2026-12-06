package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Conversation is a saved AI dialog (chat) or a drafting request (draft).
type Conversation struct {
	ID         uuid.UUID  `json:"id"`
	Kind       string     `json:"kind"`
	Title      string     `json:"title"`
	DocumentID *uuid.UUID `json:"documentId,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// AIMessage is one turn of a conversation, stored masked.
type AIMessage struct {
	Role      string          `json:"role"`
	Content   string          `json:"content"`
	Citations json.RawMessage `json:"citations"`
	CreatedAt time.Time       `json:"createdAt"`
	// Duty: the state duty card shown under a chat answer; DutySaved tells
	// the answer was saved with its card (older answers were not).
	Duty      json.RawMessage `json:"-"`
	DutySaved bool            `json:"-"`
}

const convCols = "id, kind, title, document_id, created_at, updated_at"

func scanConv(r pgx.Row) (Conversation, error) {
	var c Conversation
	err := r.Scan(&c.ID, &c.Kind, &c.Title, &c.DocumentID, &c.CreatedAt, &c.UpdatedAt)
	return c, notFound(err)
}

// CreateConversation starts a conversation of the owner.
func (s *Store) CreateConversation(ctx context.Context, owner uuid.UUID, kind, title string, docID *uuid.UUID) (Conversation, error) {
	return scanConv(s.DB.QueryRow(ctx, `INSERT INTO ai_conversations (id, owner_id, kind, title, document_id)
		VALUES ($1, $2, $3, $4, $5) RETURNING `+convCols, newID(), owner, kind, title, docID))
}

// AddAIMessage appends a message to a conversation of the owner.
func (s *Store) AddAIMessage(ctx context.Context, owner, convID uuid.UUID, role, content string, citations json.RawMessage) error {
	if len(citations) == 0 {
		citations = json.RawMessage("[]")
	}
	tag, err := s.DB.Exec(ctx, `WITH c AS (
			UPDATE ai_conversations SET updated_at = now() WHERE id = $1 AND owner_id = $2 RETURNING id
		)
		INSERT INTO ai_messages (id, conversation_id, role, content, citations)
		SELECT $3, c.id, $4, $5, $6 FROM c`, convID, owner, newID(), role, content, citations)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ListConversations returns the owner's latest conversations.
func (s *Store) ListConversations(ctx context.Context, owner uuid.UUID) ([]Conversation, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+convCols+` FROM ai_conversations WHERE owner_id = $1 ORDER BY updated_at DESC LIMIT 100`, owner)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Conversation, error) { return scanConv(r) })
}

// GetConversation returns a conversation of the owner with its messages.
func (s *Store) GetConversation(ctx context.Context, owner, id uuid.UUID) (Conversation, []AIMessage, error) {
	c, err := scanConv(s.DB.QueryRow(ctx, `SELECT `+convCols+` FROM ai_conversations WHERE id = $1 AND owner_id = $2`, id, owner))
	if err != nil {
		return c, nil, err
	}
	rows, err := s.DB.Query(ctx, `SELECT role, content, citations, created_at, duty, duty_saved FROM ai_messages WHERE conversation_id = $1 ORDER BY created_at, id`, id)
	if err != nil {
		return c, nil, err
	}
	msgs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (AIMessage, error) {
		var m AIMessage
		err := r.Scan(&m.Role, &m.Content, &m.Citations, &m.CreatedAt, &m.Duty, &m.DutySaved)
		return m, err
	})
	return c, msgs, err
}

// DeleteConversation removes a conversation of the owner.
func (s *Store) DeleteConversation(ctx context.Context, owner, id uuid.UUID) error {
	tag, err := s.DB.Exec(ctx, `DELETE FROM ai_conversations WHERE id = $1 AND owner_id = $2`, id, owner)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// AITurn is a question and its answer (or a description and the result).
type AITurn struct {
	Question, Answer string
	Citations        json.RawMessage
	// Duty: the state duty card shown under the answer, if any.
	Duty json.RawMessage
}

// SaveAITurn records a turn in one transaction. It continues convID only when
// that conversation belongs to the owner and has the same kind; otherwise
// (no id, foreign, deleted, other kind) it starts a new conversation.
func (s *Store) SaveAITurn(ctx context.Context, owner uuid.UUID, convID *uuid.UUID, kind, title string, docID *uuid.UUID, t AITurn) (uuid.UUID, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id uuid.UUID
	if convID != nil {
		err = tx.QueryRow(ctx, `UPDATE ai_conversations SET updated_at = now() WHERE id = $1 AND owner_id = $2 AND kind = $3 RETURNING id`, *convID, owner, kind).Scan(&id)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, err
		}
	}
	if id == uuid.Nil {
		id = newID()
		if _, err := tx.Exec(ctx, `INSERT INTO ai_conversations (id, owner_id, kind, title, document_id) VALUES ($1, $2, $3, $4, $5)`, id, owner, kind, title, docID); err != nil {
			return uuid.Nil, err
		}
	}
	cites := t.Citations
	if len(cites) == 0 {
		cites = json.RawMessage("[]")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO ai_messages (id, conversation_id, role, content) VALUES ($1, $2, 'user', $3)`, newID(), id, t.Question); err != nil {
		return uuid.Nil, err
	}
	// The answer is inserted after the question: ordering is by created_at, id
	// and UUIDv7 ids grow, so the pair keeps its order inside one transaction.
	if _, err := tx.Exec(ctx, `INSERT INTO ai_messages (id, conversation_id, role, content, citations, duty, duty_saved) VALUES ($1, $2, 'assistant', $3, $4, $5, true)`, newID(), id, t.Answer, cites, t.Duty); err != nil {
		return uuid.Nil, err
	}
	return id, tx.Commit(ctx)
}
