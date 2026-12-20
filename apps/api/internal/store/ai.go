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

// The title (the first question) and the message text are sealed with
// DATA_KEY (audit 09.12); title and content stay empty for new rows.
const convCols = "id, kind, title, title_enc, document_id, created_at, updated_at"

func (s *Store) scanConv(owner uuid.UUID, r pgx.Row) (Conversation, error) {
	var c Conversation
	var enc []byte
	if err := r.Scan(&c.ID, &c.Kind, &c.Title, &enc, &c.DocumentID, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return c, notFound(err)
	}
	t, err := s.openString(rowKey{owner, c.ID}, colAIConvTitle, enc, c.Title)
	c.Title = t
	return c, err
}

// insertConv adds a conversation with its sealed title.
func (s *Store) insertConv(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, owner uuid.UUID, kind, title string, docID *uuid.UUID) (Conversation, error) {
	id := newID()
	enc, err := s.sealString(rowKey{owner, id}, colAIConvTitle, title)
	if err != nil {
		return Conversation{}, err
	}
	return s.scanConv(owner, q.QueryRow(ctx, `INSERT INTO ai_conversations (id, owner_id, kind, title, title_enc, document_id)
		VALUES ($1, $2, $3, '', $4, $5) RETURNING `+convCols, id, owner, kind, enc, docID))
}

// CreateConversation starts a conversation of the owner.
func (s *Store) CreateConversation(ctx context.Context, owner uuid.UUID, kind, title string, docID *uuid.UUID) (Conversation, error) {
	return s.insertConv(ctx, s.DB, owner, kind, title, docID)
}

// AddAIMessage appends a message to a conversation of the owner.
func (s *Store) AddAIMessage(ctx context.Context, owner, convID uuid.UUID, role, content string, citations json.RawMessage) error {
	if len(citations) == 0 {
		citations = json.RawMessage("[]")
	}
	id := newID()
	enc, err := s.sealString(rowKey{owner, id}, colAIMsg, content)
	if err != nil {
		return err
	}
	tag, err := s.DB.Exec(ctx, `WITH c AS (
			UPDATE ai_conversations SET updated_at = now() WHERE id = $1 AND owner_id = $2 RETURNING id
		)
		INSERT INTO ai_messages (id, conversation_id, role, content, content_enc, citations)
		SELECT $3, c.id, $4, '', $5, $6 FROM c`, convID, owner, id, role, enc, citations)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ListConversations returns one page of the owner's conversations.
func (s *Store) ListConversations(ctx context.Context, owner uuid.UUID, limit, offset int) ([]Conversation, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+convCols+` FROM ai_conversations WHERE owner_id = $1 ORDER BY updated_at DESC, id DESC LIMIT $2 OFFSET $3`, owner, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Conversation, error) { return s.scanConv(owner, r) })
}

func (s *Store) CountConversations(ctx context.Context, owner uuid.UUID) (int, error) {
	var total int
	err := s.DB.QueryRow(ctx, `SELECT count(*) FROM ai_conversations WHERE owner_id = $1`, owner).Scan(&total)
	return total, err
}

// GetConversation returns a conversation of the owner with its messages.
func (s *Store) GetConversation(ctx context.Context, owner, id uuid.UUID) (Conversation, []AIMessage, error) {
	c, err := s.scanConv(owner, s.DB.QueryRow(ctx, `SELECT `+convCols+` FROM ai_conversations WHERE id = $1 AND owner_id = $2`, id, owner))
	if err != nil {
		return c, nil, err
	}
	rows, err := s.DB.Query(ctx, `SELECT id, role, content, content_enc, citations, created_at, duty, duty_saved FROM ai_messages WHERE conversation_id = $1 ORDER BY created_at, id`, id)
	if err != nil {
		return c, nil, err
	}
	msgs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (AIMessage, error) {
		var m AIMessage
		var mid uuid.UUID
		var enc []byte
		if err := r.Scan(&mid, &m.Role, &m.Content, &enc, &m.Citations, &m.CreatedAt, &m.Duty, &m.DutySaved); err != nil {
			return m, err
		}
		t, err := s.openString(rowKey{owner, mid}, colAIMsg, enc, m.Content)
		m.Content = t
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

// ClearHistory serializes with SaveAITurn, including when no rows exist yet.
func (s *Store) ClearHistory(ctx context.Context, owner uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE users SET history_generation=history_generation+1 WHERE id=$1", owner); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM ai_conversations WHERE owner_id=$1", owner)
		return err
	})
}

func (s *Store) HistoryGeneration(ctx context.Context, owner uuid.UUID) (int64, error) {
	var generation int64
	err := s.DB.QueryRow(ctx, "SELECT history_generation FROM users WHERE id=$1", owner).Scan(&generation)
	return generation, err
}

// AITurn is a question and its answer (or a description and the result).
type AITurn struct {
	Generation       int64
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
	var days int
	var generation int64
	if err := tx.QueryRow(ctx, "SELECT history_days,history_generation FROM users WHERE id=$1 FOR SHARE", owner).Scan(&days, &generation); err != nil {
		return uuid.Nil, err
	}
	if days == 0 || generation != t.Generation {
		return uuid.Nil, nil
	}
	var id uuid.UUID
	if convID != nil {
		err = tx.QueryRow(ctx, `UPDATE ai_conversations SET updated_at = now() WHERE id = $1 AND owner_id = $2 AND kind = $3 RETURNING id`, *convID, owner, kind).Scan(&id)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, err
		}
	}
	if id == uuid.Nil {
		c, err := s.insertConv(ctx, tx, owner, kind, title, docID)
		if err != nil {
			return uuid.Nil, err
		}
		id = c.ID
	}
	cites := t.Citations
	if len(cites) == 0 {
		cites = json.RawMessage("[]")
	}
	qID := newID()
	qEnc, err := s.sealString(rowKey{owner, qID}, colAIMsg, t.Question)
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO ai_messages (id, conversation_id, role, content, content_enc) VALUES ($1, $2, 'user', '', $3)`, qID, id, qEnc); err != nil {
		return uuid.Nil, err
	}
	// The answer is inserted after the question: ordering is by created_at, id
	// and UUIDv7 ids grow, so the pair keeps its order inside one transaction.
	aID := newID()
	aEnc, err := s.sealString(rowKey{owner, aID}, colAIMsg, t.Answer)
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO ai_messages (id, conversation_id, role, content, content_enc, citations, duty, duty_saved) VALUES ($1, $2, 'assistant', '', $3, $4, $5, true)`, aID, id, aEnc, cites, t.Duty); err != nil {
		return uuid.Nil, err
	}
	return id, tx.Commit(ctx)
}
