package store

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"github.com/dogovor-ai/api/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"time"
)

const unlinked = " NOT EXISTS (SELECT 1 FROM lawyer_requests l WHERE l.document_id=d.id AND l.status<>'closed')"
const answered = "status='answered' AND (SELECT author FROM lawyer_messages WHERE request_id=lawyer_requests.id ORDER BY id DESC LIMIT 1)='staff'"
const waiting = answered + " AND updated_at<=now()-interval '30 days' AND (warned_at IS NULL OR warned_at<updated_at)"

type RetentionResult struct{ History, Checks, Requests, Closing, Warnings int64 }

// Each predicate is shared between preview and apply. Account preferences
// are locked during writes so disabling history also covers in-flight turns.
func (s *Store) Retention(ctx context.Context, apply bool) (RetentionResult, error) {
	var r RetentionResult
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		for _, op := range []struct {
			count               *int64
			action, from, where string
		}{
			{&r.History, "DELETE FROM ", "ai_conversations c", "EXISTS(SELECT 1 FROM users u WHERE u.id=c.owner_id AND c.updated_at<=now()-make_interval(days=>CASE WHEN u.history_days=0 THEN least(90,u.previous_days) ELSE u.history_days END))"},
			{&r.Checks, "DELETE FROM ", "documents d", "NOT permanent AND (findings_enc IS NOT NULL OR check_findings IS NOT NULL) AND updated_at<=now()-interval '90 days' AND " + unlinked},
			{&r.Requests, "DELETE FROM ", "lawyer_requests", "status='closed' AND updated_at<=now()-make_interval(days=>CASE WHEN user_id IS NULL THEN 30 WHEN topic='support' THEN 90 ELSE 180 END)"},
			{&r.Closing, "UPDATE ", "lawyer_requests", answered + " AND warned_at>=updated_at AND warned_at<=now()-interval '7 days'"},
		} {
			clause := " WHERE " + op.where
			if !apply {
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+op.from+clause).Scan(op.count); err != nil {
					return err
				}
				continue
			}
			if op.action == "UPDATE " {
				clause = " SET status='closed',updated_at=now()" + clause
			}
			tag, err := tx.Exec(ctx, op.action+op.from+clause)
			if err != nil {
				return err
			}
			*op.count = tag.RowsAffected()
		}
		if _, err := tx.Exec(ctx, "DELETE FROM guest_erasure WHERE issued_at<now()-interval '30 minutes'"); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT count(*) FROM lawyer_requests WHERE "+waiting).Scan(&r.Warnings)
	})
	return r, err
}

const queueWarningsSQL = `INSERT INTO mail_jobs(queue,kind,request_id,warning_version)
 SELECT $1,'closing_warning',id,updated_at FROM lawyer_requests WHERE ` + waiting + `
 AND NOT EXISTS (SELECT FROM mail_jobs j WHERE j.kind='closing_warning'
 AND j.request_id=lawyer_requests.id AND j.warning_version=lawyer_requests.updated_at)
 ORDER BY updated_at,id LIMIT 100 ON CONFLICT DO NOTHING`

// QueueWarnings skips pending and exhausted attempts before limiting the batch.
// The unique index also covers concurrent schedulers using different snapshots.
func (s *Store) QueueWarnings(ctx context.Context, queue string) error {
	_, err := s.DB.Exec(ctx, queueWarningsSQL, queue)
	return err
}

// WarningCurrent verifies the lease and the exact unanswered request version.
func (s *Store) WarningCurrent(ctx context.Context, j MailJob) (bool, error) {
	var current bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT FROM lawyer_requests WHERE id=$1 AND `+waiting+`
 AND EXISTS(SELECT FROM mail_jobs j WHERE j.id=$2 AND j.attempts=$3
 AND j.request_id=lawyer_requests.id AND j.warning_version=lawyer_requests.updated_at AND j.locked_until>now()))`, j.RequestID, j.ID, j.Attempts).Scan(&current)
	return current, err
}

func (s *Store) RemoveDocument(ctx context.Context, owner, id uuid.UUID, linked bool) error {
	if !linked {
		return s.DeleteDocument(ctx, owner, id)
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var locked uuid.UUID
		if err := tx.QueryRow(ctx, "SELECT id FROM documents WHERE owner_id=$1 AND id=$2 FOR UPDATE", owner, id).Scan(&locked); err != nil {
			return notFound(err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM lawyer_requests WHERE user_id=$1 AND document_id=$2", owner, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM documents WHERE owner_id=$1 AND id=$2", owner, id)
		return err
	})
}
func (s *Store) ClearDrafts(ctx context.Context, owner uuid.UUID) error {
	_, err := s.DB.Exec(ctx, "DELETE FROM documents d WHERE owner_id=$1 AND draft AND "+unlinked, owner)
	return err
}
func (s *Store) guestLookup(address string) []byte {
	m := hmac.New(sha256.New, s.emailKey)
	m.Write([]byte("guest-erasure:"))
	m.Write([]byte(NormalizeEmail(address)))
	return m.Sum(nil)
}
func (s *Store) ErasureToken(ctx context.Context, email string) (string, error) {
	token := auth.NewToken()
	_, err := s.DB.Exec(ctx, "INSERT INTO guest_erasure(token_hash,address_mac) VALUES($1,$2)", auth.HashToken(token), s.guestLookup(email))
	return token, err
}
func (s *Store) EraseGuest(ctx context.Context, token string) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var mac []byte
		var issued time.Time
		if err := tx.QueryRow(ctx, "DELETE FROM guest_erasure WHERE token_hash=$1 AND issued_at>now()-interval '30 minutes' RETURNING address_mac,issued_at", auth.HashToken(token)).Scan(&mac, &issued); err != nil {
			return notFound(err)
		}
		rows, err := tx.Query(ctx, "SELECT id,guest_email_enc FROM lawyer_requests WHERE user_id IS NULL AND created_at<=$1 AND (guest_lookup=$2 OR guest_lookup IS NULL)", issued, mac)
		if err != nil {
			return err
		}
		defer rows.Close()
		var ids []uuid.UUID
		for rows.Next() {
			var id uuid.UUID
			var b []byte
			var address string
			if err := rows.Scan(&id, &b); err != nil {
				return err
			}
			raw, err := s.openJSON(rowKey{uuid.Nil, id}, colGuestEmail, b, `""`)
			if err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &address); err != nil {
				return err
			}
			if hmac.Equal(mac, s.guestLookup(address)) {
				ids = append(ids, id)
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "DELETE FROM lawyer_requests WHERE user_id IS NULL AND id=ANY($1)", ids)
		return err
	})
}

// ExportAccount enumerates owned rows without the UI page limits. Never
// serialize session credentials, password hashes, or staff-only metadata.
func (s *Store) ExportAccount(ctx context.Context, u User) (map[string]any, error) {
	out := map[string]any{"account": map[string]any{"name": u.Name, "email": u.Email, "createdAt": u.CreatedAt}}
	for _, group := range []struct {
		name, query string
		read        func(uuid.UUID) (any, error)
	}{
		{"documents", "SELECT id FROM documents WHERE owner_id=$1", func(id uuid.UUID) (any, error) { return s.GetDocument(ctx, u.ID, id) }},
		{"parties", "SELECT id FROM parties WHERE owner_id=$1", func(id uuid.UUID) (any, error) { return s.GetParty(ctx, u.ID, id) }},
		{"conversations", "SELECT id FROM ai_conversations WHERE owner_id=$1", func(id uuid.UUID) (any, error) {
			c, m, e := s.GetConversation(ctx, u.ID, id)
			return map[string]any{"conversation": c, "messages": m}, e
		}},
		{"requests", "SELECT id FROM lawyer_requests WHERE user_id=$1", func(id uuid.UUID) (any, error) {
			req, m, e := s.GetLawyerRequest(ctx, u.ID, id)
			return map[string]any{"request": req, "messages": m}, e
		}},
	} {
		rows, err := s.DB.Query(ctx, group.query, u.ID)
		if err != nil {
			return nil, err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return nil, err
		}
		items := make([]any, 0, len(ids))
		for _, id := range ids {
			item, err := group.read(id)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		out[group.name] = items
	}
	return out, nil
}
