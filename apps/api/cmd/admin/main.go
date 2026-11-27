// Command admin grants a role to a registered user:
//
//	admin -email you@example.ru [-role admin]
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
	"github.com/dogovor-ai/api/internal/store"
)

func main() {
	email := flag.String("email", "", "email of a registered user")
	role := flag.String("role", string(store.RoleAdmin), "user | editor | lawyer | admin")
	flag.Parse()
	if err := run(*email, *role); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// userErr is a message for the person running the command.
type userErr string

func (e userErr) Error() string { return string(e) }

func run(email, role string) error {
	if email == "" {
		return userErr("Укажите почту: make admin EMAIL=you@example.ru")
	}
	if !store.ValidRole(role) {
		return userErr("Неизвестная роль: user, editor, lawyer или admin")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, config.Load().DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	s := store.New(pool)
	u, err := s.SetRoleByEmail(ctx, email, store.Role(role))
	if errors.Is(err, store.ErrNotFound) {
		return userErr("Пользователь не найден: сначала зарегистрируйтесь на сайте")
	}
	if err != nil {
		return err
	}
	if err := s.AddAudit(ctx, uuid.Nil, "user.role.cli", u.ID.String(), map[string]any{"to": role}); err != nil {
		return err
	}
	fmt.Printf("%s: роль %s\n", u.Email, u.Role)
	return nil
}
