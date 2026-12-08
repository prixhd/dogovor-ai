package store

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Account email and name are sealed like documents; the row's owner is the
// account itself. Sign-in looks an address up by its keyed hash (a "blind
// index"): equal addresses give equal hashes, but the hash cannot be turned
// back into the address without the key, which lives outside the database.
const (
	colUserEmail = "users.email"
	colUserName  = "users.name"
)

var errNoEmailIndex = errors.New("store: email index key is not configured (DATA_KEY)")

// emailHash is the lookup key of an address; it normalizes first, so
// "A@x.ru " and "a@x.ru" find the same account.
func (s *Store) emailHash(email string) ([]byte, error) {
	if len(s.emailKey) == 0 {
		return nil, errNoEmailIndex
	}
	m := hmac.New(sha256.New, s.emailKey)
	m.Write([]byte(NormalizeEmail(email)))
	return m.Sum(nil), nil
}

// sealedUser is what an INSERT or UPDATE writes for an email and a name.
type sealedUser struct {
	hash, email, name []byte
}

func (s *Store) sealUser(id uuid.UUID, email, name string) (sealedUser, error) {
	var out sealedUser
	var err error
	k := rowKey{id, id}
	if out.hash, err = s.emailHash(email); err != nil {
		return out, err
	}
	if out.email, err = s.sealString(k, colUserEmail, NormalizeEmail(email)); err != nil {
		return out, err
	}
	out.name, err = s.sealString(k, colUserName, name)
	return out, err
}

// userCols lists a user's columns; scanUser reads them in this order.
const userCols = "id, email, name, password_hash, role, blocked_at, created_at, email_verified_at, email_enc, name_enc"

// scanUser reads userCols and opens the sealed email and name; rows not yet
// moved give their plain columns.
func (s *Store) scanUser(r pgx.Row) (User, error) {
	var u User
	var email *string
	var emailEnc, nameEnc []byte
	if err := r.Scan(&u.ID, &email, &u.Name, &u.PasswordHash, &u.Role, &u.BlockedAt, &u.CreatedAt, &u.EmailVerifiedAt, &emailEnc, &nameEnc); err != nil {
		return u, notFound(err)
	}
	return u, s.openUser(&u, email, emailEnc, nameEnc)
}

// openUser fills u.Email and u.Name from the sealed columns (u.Name holds
// the plain column on entry).
func (s *Store) openUser(u *User, email *string, emailEnc, nameEnc []byte) error {
	k := rowKey{u.ID, u.ID}
	var err error
	if u.Email, err = s.openString(k, colUserEmail, emailEnc, deref(email)); err != nil {
		return err
	}
	u.Name, err = s.openString(k, colUserName, nameEnc, u.Name)
	return err
}

// openEmail opens one sealed address (lists that show who did what).
func (s *Store) openEmail(id *uuid.UUID, plain *string, enc []byte) (string, error) {
	if id == nil {
		return "", nil
	}
	return s.openString(rowKey{*id, *id}, colUserEmail, enc, deref(plain))
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// byEmail is the WHERE clause that finds an account by address: by hash, or
// by the plain column for a row not moved yet. Args: hash, normalized email.
const byEmail = `(email_hash = $1 OR (email_hash IS NULL AND email = $2))`

// encryptLegacyUsers moves accounts written before encryption.
func (s *Store) encryptLegacyUsers(ctx context.Context) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, email, name FROM users WHERE email_hash IS NULL LIMIT $1 FOR UPDATE SKIP LOCKED`, legacyBatch)
		if err != nil {
			return err
		}
		type row struct {
			id    uuid.UUID
			email *string
			name  string
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
			var x row
			return x, r.Scan(&x.id, &x.email, &x.name)
		})
		if err != nil {
			return err
		}
		for _, x := range list {
			sealed, err := s.sealUser(x.id, deref(x.email), x.name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE users SET email_hash = $2, email_enc = $3, name_enc = $4, email = NULL, name = '' WHERE id = $1`,
				x.id, sealed.hash, sealed.email, sealed.name); err != nil {
				return err
			}
		}
		n = len(list)
		return nil
	})
	return n, err
}
