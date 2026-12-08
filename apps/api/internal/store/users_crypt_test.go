package store

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestAccountsAreEncryptedAtRest(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	tag := uuid.NewString()[:8]
	email := "Secret.Person-" + tag + "@Test.ru"
	u, err := s.CreateUser(ctx, email, "Секретов "+tag, "hash")
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != strings.ToLower(email) || u.Name != "Секретов "+tag {
		t.Fatalf("returned account: %+v", u)
	}
	var plainEmail *string
	var plainName string
	var hash, emailEnc, nameEnc []byte
	if err := s.DB.QueryRow(ctx, `SELECT email, name, email_hash, email_enc, name_enc FROM users WHERE id = $1`, u.ID).
		Scan(&plainEmail, &plainName, &hash, &emailEnc, &nameEnc); err != nil {
		t.Fatal(err)
	}
	if plainEmail != nil || plainName != "" {
		t.Fatalf("plain columns kept: %v %q", plainEmail, plainName)
	}
	if len(hash) != 32 || bytes.Contains(emailEnc, []byte("secret.person")) || bytes.Contains(nameEnc, []byte("Секретов")) {
		t.Fatal("email or name readable in the row")
	}

	// Sign-in finds the account by address in any case and spacing.
	got, err := s.UserByEmail(ctx, "  "+strings.ToUpper(email)+" ")
	if err != nil || got.ID != u.ID || got.Email != strings.ToLower(email) {
		t.Fatalf("by email: %+v %v", got, err)
	}
	if _, err := s.CreateUser(ctx, strings.ToUpper(email), "Другой", "hash"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("second account with the address: %v", err)
	}
	tok, _, err := s.CreateSession(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := s.SessionByToken(ctx, tok)
	if err != nil || sess.User.Email != strings.ToLower(email) || sess.User.Name != "Секретов "+tag {
		t.Fatalf("session user: %+v %v", sess.User, err)
	}

	// The admin search matches a part of the address or the name.
	for _, q := range []string{"person-" + tag, "секретов " + tag} {
		rows, total, err := s.ListUsers(ctx, q, 10, 0)
		if err != nil || total != 1 || len(rows) != 1 || rows[0].ID != u.ID {
			t.Fatalf("search %q: %d %+v %v", q, total, rows, err)
		}
	}

	// The audit list shows who acted on whom.
	if err := s.AddAudit(ctx, u.ID, "test.encrypted", u.ID.String(), nil); err != nil {
		t.Fatal(err)
	}
	entries, err := s.ListAudit(ctx, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		if e.Action == "test.encrypted" && e.Target == u.ID.String() {
			found = e.ActorEmail == u.Email && e.TargetEmail == u.Email
		}
	}
	if !found {
		t.Fatal("audit entry without the opened addresses")
	}

	// A public article shows its author's name.
	a, err := s.CreateArticle(ctx, u.ID, "Статья", "enc-author-"+tag)
	if err != nil || a.AuthorName != "Секретов "+tag {
		t.Fatalf("article author: %q %v", a.AuthorName, err)
	}
}

func TestYandexLinksASealedAccount(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	email := "ya-" + uuid.NewString()[:8] + "@test.ru"
	u, err := s.CreateUser(ctx, email, "Яндекс", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(ctx, `UPDATE users SET email_verified_at = now() WHERE id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
	got, event, err := s.UpsertYandexUser(ctx, "y-"+uuid.NewString()[:8], strings.ToUpper(email), "Яндекс")
	if err != nil || got.ID != u.ID || event != YandexLinked {
		t.Fatalf("link: %+v %q %v", got, event, err)
	}
	created, event, err := s.UpsertYandexUser(ctx, "y-"+uuid.NewString()[:8], "", "Без почты")
	if err != nil || event != YandexCreated || !strings.HasSuffix(created.Email, "@users.invalid") || created.Name != "Без почты" {
		t.Fatalf("placeholder account: %+v %q %v", created, event, err)
	}
}

func TestLegacyAccountIsMoved(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	id := newID()
	email := "legacy-" + uuid.NewString()[:8] + "@test.ru"
	if _, err := s.DB.Exec(ctx, `INSERT INTO users (id, email, name, password_hash) VALUES ($1, $2, 'Старый', 'hash')`, id, email); err != nil {
		t.Fatal(err)
	}
	// Before the move the account still signs in by its plain address.
	if u, err := s.UserByEmail(ctx, email); err != nil || u.ID != id || u.Name != "Старый" {
		t.Fatalf("legacy before move: %+v %v", u, err)
	}
	if _, err := s.EncryptLegacy(ctx); err != nil {
		t.Fatal(err)
	}
	var plain *string
	if err := s.DB.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, id).Scan(&plain); err != nil || plain != nil {
		t.Fatalf("plain email after move: %v %v", plain, err)
	}
	u, err := s.UserByEmail(ctx, strings.ToUpper(email))
	if err != nil || u.ID != id || u.Email != email || u.Name != "Старый" {
		t.Fatalf("legacy after move: %+v %v", u, err)
	}
}
