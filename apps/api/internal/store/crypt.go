package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/dogovor-ai/api/internal/seal"
)

// Column names bound into the associated data: a ciphertext opens only in
// the column and for the owner it was written for.
const (
	colPartyData    = "parties.data"
	colDocData      = "documents.data"
	colDocEdits     = "documents.edits"
	colDocBody      = "documents.body"
	colDocFindings  = "documents.check_findings"
	colDocDecisions = "documents.check_decisions"
)

var errNoCipher = errors.New("store: user data cipher is not configured (DATA_KEY)")

// WithCipher sets the cipher for documents and cards.
func (s *Store) WithCipher(b *seal.Box) *Store {
	s.cipher = b
	return s
}

func aad(owner uuid.UUID, col string) []byte {
	return append(owner[:], "|"+col...)
}

// sealJSON encrypts a JSON value; an empty value stays NULL. It checks the
// JSON as the jsonb columns did.
func (s *Store) sealJSON(owner uuid.UUID, col string, v json.RawMessage) ([]byte, error) {
	if len(v) == 0 {
		return nil, nil
	}
	if s.cipher == nil {
		return nil, errNoCipher
	}
	if !json.Valid(v) {
		return nil, errors.New("store: invalid JSON in " + col)
	}
	return s.cipher.Seal(v, aad(owner, col))
}

// openJSON decrypts a value; NULL gives def (or nil when def is empty).
func (s *Store) openJSON(owner uuid.UUID, col string, c []byte, def string) (json.RawMessage, error) {
	if c == nil {
		if def == "" {
			return nil, nil
		}
		return json.RawMessage(def), nil
	}
	if s.cipher == nil {
		return nil, errNoCipher
	}
	p, err := s.cipher.Open(c, aad(owner, col))
	if err != nil {
		return nil, errors.New("store: cannot decrypt user data (wrong DATA_KEY or tampered row)")
	}
	return p, nil
}

const legacyBatch = 200

// EncryptLegacy moves rows written before encryption into the encrypted
// columns and empties the plain ones. Safe to run on every start and from
// several instances (rows are locked, already moved rows are skipped).
func (s *Store) EncryptLegacy(ctx context.Context) (int, error) {
	if s.cipher == nil {
		return 0, errNoCipher
	}
	total := 0
	for _, step := range []func(context.Context) (int, error){s.encryptLegacyParties, s.encryptLegacyDocuments} {
		for {
			n, err := step(ctx)
			total += n
			if err != nil {
				return total, err
			}
			if n < legacyBatch {
				break
			}
		}
	}
	return total, nil
}

func (s *Store) encryptLegacyParties(ctx context.Context) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, owner_id, data FROM parties WHERE data_enc IS NULL LIMIT $1 FOR UPDATE SKIP LOCKED`, legacyBatch)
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
			enc, err := s.sealJSON(x.owner, colPartyData, orEmpty(x.data))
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

func (s *Store) encryptLegacyDocuments(ctx context.Context) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, owner_id, data, edits, body, check_findings, check_decisions
			FROM documents WHERE data_enc IS NULL LIMIT $1 FOR UPDATE SKIP LOCKED`, legacyBatch)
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
			d, e, b, f, dec, err := s.sealDoc(x.owner, x.data, x.edits, x.body, x.findings, x.decision)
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
