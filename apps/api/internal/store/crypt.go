package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/dogovor-ai/api/internal/seal"
)

// Column names bound into the associated data: a ciphertext opens only in
// the column, row and for the owner it was written for.
const (
	colPartyData    = "parties.data"
	colDocData      = "documents.data"
	colDocEdits     = "documents.edits"
	colDocBody      = "documents.body"
	colDocFindings  = "documents.check_findings"
	colDocDecisions = "documents.check_decisions"
	colLawyerData   = "lawyer_requests.data"
	colLawyerEdits  = "lawyer_requests.edits"
	colLawyerMsg    = "lawyer_messages.text"
	colGuestEmail   = "lawyer_requests.guest_email"
	colAIMsg        = "ai_messages.content"
	colAIConvTitle  = "ai_conversations.title"
	colDocTitle     = "documents.title"
	colPartyTitle   = "parties.title"
	colLawyerTitle  = "lawyer_requests.title"
)

// sealString encrypts a text value (AI history).
func (s *Store) sealString(k rowKey, col, v string) ([]byte, error) {
	if s.cipher == nil {
		return nil, errNoCipher
	}
	return s.cipher.Seal([]byte(v), aad(k, col))
}

// openString decrypts a text value; rows written before encryption (nil
// ciphertext) give their plain column.
func (s *Store) openString(k rowKey, col string, c []byte, plain string) (string, error) {
	if c == nil {
		return plain, nil
	}
	if s.cipher == nil {
		return "", errNoCipher
	}
	p, err := s.cipher.Open(c, aad(k, col))
	if err != nil {
		return "", errors.New("store: cannot decrypt user data (wrong DATA_KEY or tampered row)")
	}
	return string(p), nil
}

var errNoCipher = errors.New("store: user data cipher is not configured (DATA_KEY)")

// ErrWrongDataKey means DATA_KEY differs from the key the database was
// encrypted with.
var ErrWrongDataKey = errors.New("DATA_KEY does not match the key this database was encrypted with")

// rowKey identifies the row a ciphertext belongs to.
type rowKey struct{ owner, id uuid.UUID }

// WithCipher sets the cipher for documents and cards.
func (s *Store) WithCipher(b *seal.Box) *Store {
	s.cipher = b
	s.emailKey = b.IndexKey()
	return s
}

func aad(k rowKey, col string) []byte {
	b := append(k.owner[:], k.id[:]...)
	return append(b, "|"+col...)
}

// sealJSON encrypts a JSON value; an empty value stays NULL. It checks the
// JSON as the jsonb columns did.
func (s *Store) sealJSON(k rowKey, col string, v json.RawMessage) ([]byte, error) {
	if len(v) == 0 {
		return nil, nil
	}
	if s.cipher == nil {
		return nil, errNoCipher
	}
	if !json.Valid(v) {
		return nil, errors.New("store: invalid JSON in " + col)
	}
	return s.cipher.Seal(v, aad(k, col))
}

// openJSON decrypts a value; NULL gives def (or nil when def is empty).
func (s *Store) openJSON(k rowKey, col string, c []byte, def string) (json.RawMessage, error) {
	if c == nil {
		if def == "" {
			return nil, nil
		}
		return json.RawMessage(def), nil
	}
	if s.cipher == nil {
		return nil, errNoCipher
	}
	p, err := s.cipher.Open(c, aad(k, col))
	if err != nil {
		return nil, errors.New("store: cannot decrypt user data (wrong DATA_KEY or tampered row)")
	}
	return p, nil
}

// ---------- key check ----------

var keyCheckPlain = []byte("dogovor-ai data key check")

// CheckDataKey makes sure DATA_KEY is the key this database uses: the first
// start stores a sealed known value, later starts must open it.
func (s *Store) CheckDataKey(ctx context.Context) error {
	if s.cipher == nil {
		return errNoCipher
	}
	sealed, err := s.cipher.Seal(keyCheckPlain, []byte("key_checks.data"))
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO key_checks (name, sealed) VALUES ('data', $1) ON CONFLICT DO NOTHING`, sealed); err != nil {
		return err
	}
	var stored []byte
	if err := s.DB.QueryRow(ctx, `SELECT sealed FROM key_checks WHERE name = 'data'`).Scan(&stored); err != nil {
		return err
	}
	p, err := s.cipher.Open(stored, []byte("key_checks.data"))
	if err != nil || !bytes.Equal(p, keyCheckPlain) {
		return ErrWrongDataKey
	}
	return nil
}

// ---------- moving rows written before encryption ----------

const legacyBatch = 200

// EncryptLegacy moves rows written before encryption into the encrypted
// columns and empties the plain ones, until none is left. Safe to run on
// every start and from several instances (rows are locked; a row locked by
// another instance is that instance's to move).
func (s *Store) EncryptLegacy(ctx context.Context) (int, error) {
	if s.cipher == nil {
		return 0, errNoCipher
	}
	total := 0
	for _, step := range []func(context.Context) (int, error){
		func(ctx context.Context) (int, error) { return s.encryptLegacyParties(ctx, uuid.Nil, uuid.Nil) },
		func(ctx context.Context) (int, error) { return s.encryptLegacyDocuments(ctx, uuid.Nil, uuid.Nil) },
		func(ctx context.Context) (int, error) {
			return s.encryptLegacyTitles(ctx, titleDocuments, uuid.Nil, uuid.Nil)
		},
		func(ctx context.Context) (int, error) {
			return s.encryptLegacyTitles(ctx, titleParties, uuid.Nil, uuid.Nil)
		},
		func(ctx context.Context) (int, error) {
			return s.encryptLegacyTitles(ctx, titleLawyer, uuid.Nil, uuid.Nil)
		},
		s.encryptLegacyUsers,
	} {
		for {
			n, err := step(ctx)
			total += n
			if err != nil {
				return total, err
			}
			if n == 0 {
				break
			}
		}
	}
	return total, nil
}

// VacuumUserData rewrites the tables so the old plain row versions are
// removed from the data files (an UPDATE only marks them dead).
func (s *Store) VacuumUserData(ctx context.Context) error {
	_, err := s.DB.Exec(ctx, `VACUUM FULL parties, documents, lawyer_requests, users`)
	return err
}

// encryptLegacyDocument moves one row before a partial update, so the
// update never mixes an encrypted column with plain ones.
func (s *Store) encryptLegacyDocument(ctx context.Context, owner, id uuid.UUID) error {
	if _, err := s.encryptLegacyDocuments(ctx, owner, id); err != nil {
		return err
	}
	_, err := s.encryptLegacyTitles(ctx, titleDocuments, owner, id)
	return err
}

// titleTable describes a table whose plain title column is moved to
// title_enc. ownerExpr is the owner part of the row key (a guest request
// has no user: uuid.Nil, as ownerKey gives).
type titleTable struct {
	table, ownerExpr, col string
}

var (
	titleDocuments = titleTable{"documents", "owner_id", colDocTitle}
	titleParties   = titleTable{"parties", "owner_id", colPartyTitle}
	titleLawyer    = titleTable{"lawyer_requests", "COALESCE(user_id, '00000000-0000-0000-0000-000000000000'::uuid)", colLawyerTitle}
)

// encryptLegacyTitles seals plain titles (title_enc IS NULL AND title <> ”)
// and empties the plain column. With id set it moves that row only (and
// waits for its lock); owner is then the row's owner (documents, cards).
func (s *Store) encryptLegacyTitles(ctx context.Context, t titleTable, owner, id uuid.UUID) (int, error) {
	n := 0
	where, args := rowFilter(owner, id)
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		lock := " FOR UPDATE SKIP LOCKED"
		if id != uuid.Nil {
			lock = " FOR UPDATE"
		}
		rows, err := tx.Query(ctx, `SELECT id, `+t.ownerExpr+`, title FROM `+t.table+` WHERE title_enc IS NULL AND title <> ''`+where+` LIMIT $1`+lock, args...)
		if err != nil {
			return err
		}
		type row struct {
			id, owner uuid.UUID
			title     string
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
			var x row
			return x, r.Scan(&x.id, &x.owner, &x.title)
		})
		if err != nil {
			return err
		}
		for _, x := range list {
			enc, err := s.sealString(rowKey{x.owner, x.id}, t.col, x.title)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE `+t.table+` SET title_enc = $2, title = '' WHERE id = $1`, x.id, enc); err != nil {
				return err
			}
		}
		n = len(list)
		return nil
	})
	return n, err
}

// rowFilter limits a batch to one row of one owner when id is set.
func rowFilter(owner, id uuid.UUID) (string, []any) {
	if id == uuid.Nil {
		return "", []any{legacyBatch}
	}
	return " AND id = $2 AND owner_id = $3", []any{legacyBatch, id, owner}
}

func (s *Store) encryptLegacyParties(ctx context.Context, owner, id uuid.UUID) (int, error) {
	n := 0
	where, args := rowFilter(owner, id)
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, owner_id, data FROM parties WHERE data_enc IS NULL`+where+` LIMIT $1 FOR UPDATE SKIP LOCKED`, args...)
		if err != nil {
			return err
		}
		type row struct {
			id, owner uuid.UUID
			data      []byte
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
			var x row
			return x, r.Scan(&x.id, &x.owner, &x.data)
		})
		if err != nil {
			return err
		}
		for _, x := range list {
			enc, err := s.sealJSON(rowKey{x.owner, x.id}, colPartyData, orEmpty(x.data))
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE parties SET data_enc = $2, data = '{}' WHERE id = $1`, x.id, enc); err != nil {
				return err
			}
		}
		n = len(list)
		return nil
	})
	return n, err
}

func (s *Store) encryptLegacyDocuments(ctx context.Context, owner, id uuid.UUID) (int, error) {
	n := 0
	where, args := rowFilter(owner, id)
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// A single row waits for its lock (a concurrent write must see it moved).
		lock := " FOR UPDATE SKIP LOCKED"
		if id != uuid.Nil {
			lock = " FOR UPDATE"
		}
		rows, err := tx.Query(ctx, `SELECT id, owner_id, data, edits, body, check_findings, check_decisions
			FROM documents WHERE data_enc IS NULL`+where+` LIMIT $1`+lock, args...)
		if err != nil {
			return err
		}
		type row struct {
			id, owner                             uuid.UUID
			data, edits, body, findings, decision []byte
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
			var x row
			return x, r.Scan(&x.id, &x.owner, &x.data, &x.edits, &x.body, &x.findings, &x.decision)
		})
		if err != nil {
			return err
		}
		for _, x := range list {
			d, e, b, f, dec, err := s.sealDoc(rowKey{x.owner, x.id}, x.data, x.edits, x.body, x.findings, x.decision)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE documents SET data_enc = $2, edits_enc = $3, body_enc = $4, findings_enc = $5, decisions_enc = $6,
				data = '{}', edits = '{}', body = NULL, check_findings = NULL, check_decisions = NULL WHERE id = $1`, x.id, d, e, b, f, dec); err != nil {
				return err
			}
		}
		n = len(list)
		return nil
	})
	return n, err
}

// DataCheck counts rows that open with the configured key.
type DataCheck struct{ Documents, Parties, Failed int }

// CheckAllData decrypts every document and card: the check after restoring a
// backup (right DATA_KEY, no damaged rows).
func (s *Store) CheckAllData(ctx context.Context) (DataCheck, error) {
	var c DataCheck
	if err := s.CheckDataKey(ctx); err != nil {
		return c, err
	}
	rows, err := s.DB.Query(ctx, `SELECT `+docCols+` FROM documents`)
	if err != nil {
		return c, err
	}
	for rows.Next() {
		if _, err := s.scanDoc(rows); err != nil {
			c.Failed++
		} else {
			c.Documents++
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return c, err
	}
	prows, err := s.DB.Query(ctx, `SELECT `+partyCols+` FROM parties`)
	if err != nil {
		return c, err
	}
	for prows.Next() {
		if _, err := s.scanParty(prows); err != nil {
			c.Failed++
		} else {
			c.Parties++
		}
	}
	prows.Close()
	return c, prows.Err()
}
