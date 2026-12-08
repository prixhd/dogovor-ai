// Command admin grants a role to a registered user, or resets their
// second factor (when the only admin has lost it):
//
//	admin -email you@example.ru [-role admin]
//	admin -email you@example.ru -reset-mfa
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/config"
	"github.com/dogovor-ai/api/internal/db"
	"github.com/dogovor-ai/api/internal/seal"
	"github.com/dogovor-ai/api/internal/store"
)

func main() {
	email := flag.String("email", "", "email of a registered user")
	role := flag.String("role", string(store.RoleAdmin), "user | editor | lawyer | admin")
	resetMFA := flag.Bool("reset-mfa", false, "reset two-factor sign-in and end all sessions (role unchanged)")
	checkData := flag.Bool("check-data", false, "check DATA_KEY and decrypt every document and card (after restoring a backup)")
	flag.Parse()
	if *checkData {
		if err := runCheckData(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(*email, *role, *resetMFA); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// userErr is a message for the person running the command.
type userErr string

func (e userErr) Error() string { return string(e) }

func run(email, role string, resetMFA bool) error {
	if email == "" {
		return userErr("Укажите почту: make admin EMAIL=you@example.ru")
	}
	if !resetMFA && !store.ValidRole(role) {
		return userErr("Неизвестная роль: user, editor, lawyer или admin")
	}
	ctx := context.Background()
	cfg := config.Load()
	// Accounts are found by a keyed hash of the address and their email is
	// sealed: both need DATA_KEY.
	box, err := dataBox(cfg)
	if err != nil {
		return err
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	msg, err := apply(ctx, store.New(pool).WithCipher(box), email, role, resetMFA)
	if err != nil {
		return err
	}
	fmt.Println(msg)
	return nil
}

// apply does the work against the store and returns the message to print.
func apply(ctx context.Context, s *store.Store, email, role string, resetMFA bool) (string, error) {
	u, err := s.UserByEmail(ctx, email)
	if errors.Is(err, store.ErrNotFound) {
		return "", userErr("Пользователь не найден: сначала зарегистрируйтесь на сайте")
	}
	if err != nil {
		return "", err
	}
	if resetMFA {
		if err := s.ResetMFA(ctx, u.ID); err != nil {
			return "", err
		}
		if err := s.AddAudit(ctx, uuid.Nil, "mfa.reset.cli", u.ID.String(), nil); err != nil {
			return "", err
		}
		return u.Email + ": 2FA сброшена, сессии завершены", nil
	}
	u, err = s.SetRoleByEmail(ctx, email, store.Role(role))
	if err != nil {
		return "", err
	}
	if err := s.AddAudit(ctx, uuid.Nil, "user.role.cli", u.ID.String(), map[string]any{"to": role}); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s: роль %s", u.Email, u.Role), nil
}

// runCheckData opens the database with DATA_KEY and decrypts every row.
func runCheckData() error {
	ctx := context.Background()
	cfg := config.Load()
	box, err := dataBox(cfg)
	if err != nil {
		return err
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	c, err := store.New(pool).WithCipher(box).CheckAllData(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("Документов: %d, карточек: %d, не расшифровано: %d\n", c.Documents, c.Parties, c.Failed)
	if c.Failed > 0 {
		return userErr("Часть данных не расшифровалась: проверьте DATA_KEY")
	}
	return nil
}

// dataBox builds the user data cipher from DATA_KEY.
func dataBox(cfg config.Config) (*seal.Box, error) {
	master, err := seal.MasterKey("DATA_KEY", cfg.DataKey)
	if err != nil {
		return nil, err
	}
	return seal.New(master, seal.PurposeUserData)
}
