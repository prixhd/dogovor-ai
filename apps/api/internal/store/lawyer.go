package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Statuses of a request to the lawyer.
const (
	LawyerNew      = "new"
	LawyerAnswered = "answered"
	LawyerClosed   = "closed"
)

// Topics of a request: to the lawyer (signed-in users only) or to the site's
// support (guests too).
const (
	TopicLawyer  = "lawyer"
	TopicSupport = "support"
)

// ErrLawyerOpenExists: the saved document already has a request that is not
// closed. The error is an OpenRequestError carrying that request's id.
var ErrLawyerOpenExists = errors.New("open request exists")

// OpenRequestError names the open request a new one collided with.
type OpenRequestError struct{ ID uuid.UUID }

func (e OpenRequestError) Error() string   { return ErrLawyerOpenExists.Error() }
func (e OpenRequestError) Is(t error) bool { return t == ErrLawyerOpenExists }

// LawyerRequest is a document a user sent to the lawyer. Data and Edits are
// the snapshot at sending time (empty in lists).
type LawyerRequest struct {
	ID              uuid.UUID       `json:"id"`
	UserID          *uuid.UUID      `json:"-"` // nil: a guest's support request
	DocumentID      *uuid.UUID      `json:"documentId,omitempty"`
	TemplateSlug    string          `json:"templateSlug"`
	TemplateVersion int             `json:"templateVersion"`
	Title           string          `json:"title"`
	Data            json.RawMessage `json:"data,omitempty"`
	Edits           json.RawMessage `json:"edits,omitempty"`
	Complete        bool            `json:"complete"`
	Status          string          `json:"status"`
	Topic           string          `json:"topic"`
	Category        string          `json:"category"`
	// GuestEmail: the address a guest left for the reply (admin card only).
	GuestEmail string `json:"guestEmail,omitempty"`
	// Unread: user messages after the last staff message (admin lists).
	Unread    int       `json:"unread"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// LawyerMessage is one message of the conversation.
type LawyerMessage struct {
	ID        int64     `json:"id"`
	Author    string    `json:"author"` // "user" | "staff"
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"createdAt"`
}

const lawyerListCols = "r.id, r.user_id, r.document_id, r.template_slug, r.template_version, r.title, r.complete, r.status, r.topic, r.category, r.created_at, r.updated_at, r.title_enc"

func (s *Store) scanLawyerListRow(row pgx.Row, extra ...any) (LawyerRequest, error) {
	var r LawyerRequest
	var encTitle []byte
	dst := append([]any{&r.ID, &r.UserID, &r.DocumentID, &r.TemplateSlug, &r.TemplateVersion, &r.Title, &r.Complete, &r.Status, &r.Topic, &r.Category, &r.CreatedAt, &r.UpdatedAt, &encTitle}, extra...)
	if err := row.Scan(dst...); err != nil {
		return r, notFound(err)
	}
	var err error
	r.Title, err = s.openString(rowKey{ownerKey(r.UserID), r.ID}, colLawyerTitle, encTitle, r.Title)
	return r, err
}

// ownerKey is the owner part of a request's row key: uuid.Nil for a guest.
func ownerKey(owner *uuid.UUID) uuid.UUID {
	if owner == nil {
		return uuid.Nil
	}
	return *owner
}

func (s *Store) sealText(k rowKey, text string) ([]byte, error) {
	b, _ := json.Marshal(text)
	return s.sealJSON(k, colLawyerMsg, b)
}

// CreateLawyerRequest stores a snapshot and, if given, the user's first message.
func (s *Store) CreateLawyerRequest(ctx context.Context, owner uuid.UUID, docID *uuid.UUID, slug string, version int, title string, data, edits json.RawMessage, complete bool, firstMsg string, noticeQueue ...string) (LawyerRequest, error) {
	id := newID()
	k := rowKey{owner, id}
	encData, err := s.sealJSON(k, colLawyerData, orEmpty(data))
	if err != nil {
		return LawyerRequest{}, err
	}
	encEdits, err := s.sealJSON(k, colLawyerEdits, orEmpty(edits))
	if err != nil {
		return LawyerRequest{}, err
	}
	var encMsg []byte
	if firstMsg != "" {
		if encMsg, err = s.sealText(k, firstMsg); err != nil {
			return LawyerRequest{}, err
		}
	}
	encTitle, err := s.sealString(k, colLawyerTitle, title)
	if err != nil {
		return LawyerRequest{}, err
	}
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO lawyer_requests (id, user_id, document_id, template_slug, template_version, title, title_enc, data_enc, edits_enc, complete)
			VALUES ($1, $2, $3, $4, $5, '', $6, $7, $8, $9)`, id, owner, docID, slug, version, encTitle, encData, encEdits, complete); err != nil {
			return err
		}
		if encMsg != nil {
			if _, err := tx.Exec(ctx, `INSERT INTO lawyer_messages (request_id, author, text_enc) VALUES ($1, 'user', $2)`, id, encMsg); err != nil {
				return err
			}
		}
		if len(noticeQueue) > 0 {
			return enqueueStaffNotice(ctx, tx, noticeQueue[0], id, nil)
		}
		return nil
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "lawyer_requests_open_doc" && docID != nil {
		open, ferr := s.OpenLawyerRequestForDoc(ctx, owner, *docID)
		if ferr != nil {
			return LawyerRequest{}, ferr
		}
		return LawyerRequest{}, OpenRequestError{ID: open}
	}
	if err != nil {
		return LawyerRequest{}, err
	}
	r, _, err := s.GetLawyerRequest(ctx, owner, id)
	return r, err
}

// SupportInput is a request from the help widget: no document. Owner nil is a
// guest, who must leave GuestEmail (and may only write to support: the
// database refuses anything else).
type SupportInput struct {
	Owner       *uuid.UUID
	GuestEmail  string
	Topic       string
	Category    string
	Title       string
	Message     string
	NoticeQueue string
}

// CreateSupportRequest stores a widget request with its first message.
func (s *Store) CreateSupportRequest(ctx context.Context, in SupportInput) (LawyerRequest, error) {
	id := newID()
	k := rowKey{ownerKey(in.Owner), id}
	empty, err := s.sealJSON(k, colLawyerData, []byte("{}"))
	if err != nil {
		return LawyerRequest{}, err
	}
	emptyEdits, err := s.sealJSON(k, colLawyerEdits, []byte("{}"))
	if err != nil {
		return LawyerRequest{}, err
	}
	msg, err := s.sealText(k, in.Message)
	if err != nil {
		return LawyerRequest{}, err
	}
	var email, lookup []byte
	if in.GuestEmail != "" {
		lookup = s.guestLookup(in.GuestEmail)
		b, _ := json.Marshal(in.GuestEmail)
		if email, err = s.sealJSON(k, colGuestEmail, b); err != nil {
			return LawyerRequest{}, err
		}
	}
	encTitle, err := s.sealString(k, colLawyerTitle, in.Title)
	if err != nil {
		return LawyerRequest{}, err
	}
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO lawyer_requests (id, user_id, template_slug, template_version, title, title_enc, data_enc, edits_enc, complete, topic, category, guest_email_enc,guest_lookup)
			VALUES ($1, $2, '', 0, '', $3, $4, $5, true, $6, $7, $8,$9)`, id, in.Owner, encTitle, empty, emptyEdits, in.Topic, in.Category, email, lookup); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO lawyer_messages (request_id, author, text_enc) VALUES ($1, 'user', $2)`, id, msg); err != nil {
			return err
		}
		return enqueueStaffNotice(ctx, tx, in.NoticeQueue, id, nil)
	})
	if err != nil {
		return LawyerRequest{}, err
	}
	r, _, err := s.getLawyer(ctx, nil, id)
	r.Data, r.Edits, r.GuestEmail = nil, nil, ""
	return r, err
}

// StaffMessage returns one staff message of a request (the reply a guest
// gets by email); ErrNotFound if it is not a staff message of that request.
func (s *Store) StaffMessage(ctx context.Context, requestID uuid.UUID, msgID int64) (string, error) {
	var owner *uuid.UUID
	var enc []byte
	err := s.DB.QueryRow(ctx, `SELECT r.user_id, m.text_enc FROM lawyer_messages m JOIN lawyer_requests r ON r.id = m.request_id
		WHERE m.request_id = $1 AND m.id = $2 AND m.author = 'staff'`, requestID, msgID).Scan(&owner, &enc)
	if err != nil {
		return "", notFound(err)
	}
	raw, err := s.openJSON(rowKey{ownerKey(owner), requestID}, colLawyerMsg, enc, "")
	if err != nil {
		return "", err
	}
	var text string
	return text, json.Unmarshal(raw, &text)
}

// OpenLawyerRequestForDoc returns the request for a saved document that is
// not closed, or ErrNotFound.
func (s *Store) OpenLawyerRequestForDoc(ctx context.Context, owner, docID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.DB.QueryRow(ctx, `SELECT id FROM lawyer_requests WHERE user_id = $1 AND document_id = $2 AND status <> 'closed'`, owner, docID).Scan(&id)
	return id, notFound(err)
}

// ListLawyerRequests lists the user's requests, newest activity first,
// without the snapshot.
func (s *Store) ListLawyerRequests(ctx context.Context, owner uuid.UUID) ([]LawyerRequest, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+lawyerListCols+` FROM lawyer_requests r WHERE r.user_id = $1 ORDER BY r.updated_at DESC`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LawyerRequest{}
	for rows.Next() {
		r, err := s.scanLawyerListRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// getLawyer reads a request with its snapshot and messages; owner nil means
// any owner (admins).
func (s *Store) getLawyer(ctx context.Context, owner *uuid.UUID, id uuid.UUID) (LawyerRequest, []LawyerMessage, error) {
	var encData, encEdits []byte
	var encEmail []byte
	r, err := s.scanLawyerListRow(s.DB.QueryRow(ctx, `SELECT `+lawyerListCols+`, r.data_enc, r.edits_enc, r.guest_email_enc FROM lawyer_requests r
		WHERE r.id = $1 AND ($2::uuid IS NULL OR r.user_id = $2)`, id, owner), &encData, &encEdits, &encEmail)
	if err != nil {
		return r, nil, err
	}
	k := rowKey{ownerKey(r.UserID), r.ID}
	if encEmail != nil && owner == nil {
		raw, err := s.openJSON(k, colGuestEmail, encEmail, `""`)
		if err != nil {
			return r, nil, err
		}
		if err := json.Unmarshal(raw, &r.GuestEmail); err != nil {
			return r, nil, err
		}
	}
	if r.Data, err = s.openJSON(k, colLawyerData, encData, "{}"); err != nil {
		return r, nil, err
	}
	if r.Edits, err = s.openJSON(k, colLawyerEdits, encEdits, "{}"); err != nil {
		return r, nil, err
	}
	rows, err := s.DB.Query(ctx, `SELECT id, author, text_enc, created_at FROM lawyer_messages WHERE request_id = $1 ORDER BY id`, id)
	if err != nil {
		return r, nil, err
	}
	defer rows.Close()
	msgs := []LawyerMessage{}
	for rows.Next() {
		var m LawyerMessage
		var enc []byte
		if err := rows.Scan(&m.ID, &m.Author, &enc, &m.CreatedAt); err != nil {
			return r, nil, err
		}
		raw, err := s.openJSON(k, colLawyerMsg, enc, "")
		if err != nil {
			return r, nil, err
		}
		if err := json.Unmarshal(raw, &m.Text); err != nil {
			return r, nil, err
		}
		msgs = append(msgs, m)
	}
	return r, msgs, rows.Err()
}

// GetLawyerRequest returns the owner's request; another user's is ErrNotFound.
func (s *Store) GetLawyerRequest(ctx context.Context, owner, id uuid.UUID) (LawyerRequest, []LawyerMessage, error) {
	return s.getLawyer(ctx, &owner, id)
}

// LawyerRequestTopic returns a request's topic (lawyer or support).
func (s *Store) LawyerRequestTopic(ctx context.Context, id uuid.UUID) (string, error) {
	var topic string
	err := s.DB.QueryRow(ctx, `SELECT topic FROM lawyer_requests WHERE id = $1`, id).Scan(&topic)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return topic, err
}

// OwnLawyerRequestTopic returns the topic of a request that belongs to
// user; ErrNotFound for anyone else's. Nothing is decrypted.
func (s *Store) OwnLawyerRequestTopic(ctx context.Context, user, id uuid.UUID) (string, error) {
	var topic string
	err := s.DB.QueryRow(ctx, `SELECT topic FROM lawyer_requests WHERE id = $1 AND user_id = $2`, id, user).Scan(&topic)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return topic, err
}

// AdminGetLawyerRequest returns any request (admins only: checked by the caller).
func (s *Store) AdminGetLawyerRequest(ctx context.Context, id uuid.UUID) (LawyerRequest, []LawyerMessage, error) {
	return s.getLawyer(ctx, nil, id)
}

// AddLawyerMessage adds a message: a user's sets the status to new, a staff
// member's to answered. It returns the status before the change.
func (s *Store) AddLawyerMessage(ctx context.Context, requestID uuid.UUID, author string, staffID *uuid.UUID, text string) (string, error) {
	prev, _, err := s.addLawyerMessage(ctx, requestID, author, staffID, text, "")
	return prev, err
}

// AddStaffMessage adds a staff reply and returns its id (the guest's reply
// email names it).
func (s *Store) AddStaffMessage(ctx context.Context, requestID uuid.UUID, staffID *uuid.UUID, text string) (int64, error) {
	_, id, err := s.addLawyerMessage(ctx, requestID, "staff", staffID, text, "")
	return id, err
}

// ReplyWithMail saves the reply and its notification together.
func (s *Store) ReplyWithMail(ctx context.Context, requestID, staffID uuid.UUID, text, queue string) error {
	_, _, err := s.addLawyerMessage(ctx, requestID, "staff", &staffID, text, queue)
	return err
}

// UserMessageWithNotice notifies staff when a reply returns a request to New.
func (s *Store) UserMessageWithNotice(ctx context.Context, id uuid.UUID, text, queue string) error {
	_, _, err := s.addLawyerMessage(ctx, id, "user", nil, text, queue)
	return err
}

func enqueueStaffNotice(ctx context.Context, tx pgx.Tx, queue string, id uuid.UUID, msgID *int64) error {
	if queue == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO mail_jobs (queue, kind, request_id, message_id) VALUES ($1,$2,$3,$4)`, queue, MailStaffNotice, id, msgID)
	return err
}

func (s *Store) addLawyerMessage(ctx context.Context, requestID uuid.UUID, author string, staffID *uuid.UUID, text, queue string) (string, int64, error) {
	status := LawyerNew
	if author == "staff" {
		status = LawyerAnswered
	} else if author != "user" {
		return "", 0, errors.New("store: unknown message author")
	}
	var prev string
	var msgID int64
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var owner *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT user_id, status FROM lawyer_requests WHERE id = $1 FOR UPDATE`, requestID).Scan(&owner, &prev); err != nil {
			return notFound(err)
		}
		enc, err := s.sealText(rowKey{ownerKey(owner), requestID}, text)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO lawyer_messages (request_id, author, staff_id, text_enc) VALUES ($1, $2, $3, $4) RETURNING id`, requestID, author, staffID, enc).Scan(&msgID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, setLawyerStatusSQL, requestID, status); err != nil {
			return err
		}
		if queue == "" {
			return nil
		}
		if author == "user" {
			if prev != LawyerNew {
				return enqueueStaffNotice(ctx, tx, queue, requestID, &msgID)
			}
			return nil
		}
		if owner == nil {
			_, err = tx.Exec(ctx, `INSERT INTO mail_jobs (queue, kind, request_id, message_id) VALUES ($1,$2,$3,$4)`, queue, MailSupportReply, requestID, msgID)
		} else {
			_, err = tx.Exec(ctx, `INSERT INTO mail_jobs (queue, kind, user_id, request_id) VALUES ($1,$2,$3,$4)`, queue, MailLawyerReply, owner, requestID)
		}
		return err
	})
	return prev, msgID, err
}

// DeleteLawyerRequest removes the owner's request with its messages.
func (s *Store) DeleteLawyerRequest(ctx context.Context, owner, id uuid.UUID) error {
	tag, err := s.DB.Exec(ctx, `DELETE FROM lawyer_requests WHERE id = $1 AND user_id = $2`, id, owner)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AdminListLawyerRequests lists requests of a status and topic ("" for all), newest
// activity first, with the number of user messages after the last staff one.
func (s *Store) AdminListLawyerRequests(ctx context.Context, status, topic string) ([]LawyerRequest, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+lawyerListCols+`,
		(SELECT count(*) FROM lawyer_messages m WHERE m.request_id = r.id AND m.author = 'user'
		   AND m.id > COALESCE((SELECT max(id) FROM lawyer_messages x WHERE x.request_id = r.id AND x.author = 'staff'), 0))
		FROM lawyer_requests r WHERE ($1 = '' OR r.status = $1) AND ($2 = '' OR r.topic = $2) ORDER BY r.updated_at DESC LIMIT 500`, status, topic)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LawyerRequest{}
	for rows.Next() {
		var unread int
		r, err := s.scanLawyerListRow(rows, &unread)
		if err != nil {
			return nil, err
		}
		r.Unread = unread
		out = append(out, r)
	}
	return out, rows.Err()
}

// setLawyerStatusSQL sets a request's status ($1 id, $2 status). A closed
// request that comes back to life while its document already has another open
// request lets go of the document: the snapshot stays, and the one-open rule
// (index lawyer_requests_open_doc) holds.
const setLawyerStatusSQL = `UPDATE lawyer_requests r SET status = $2::text, updated_at = now(),
	document_id = CASE WHEN r.status = 'closed' AND $2::text <> 'closed' AND EXISTS (
		SELECT 1 FROM lawyer_requests o WHERE o.user_id = r.user_id AND o.document_id = r.document_id
		  AND o.id <> r.id AND o.status <> 'closed') THEN NULL ELSE r.document_id END
	WHERE r.id = $1`

// SetLawyerStatus sets a request's status (admins: closed or new).
func (s *Store) SetLawyerStatus(ctx context.Context, id uuid.UUID, status string) error {
	if status != LawyerNew && status != LawyerAnswered && status != LawyerClosed {
		return errors.New("store: unknown lawyer request status")
	}
	tag, err := s.DB.Exec(ctx, setLawyerStatusSQL, id, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
