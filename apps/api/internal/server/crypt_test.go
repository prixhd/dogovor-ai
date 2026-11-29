package server

import (
	"context"
	"strings"
	"testing"

	"github.com/dogovor-ai/api/internal/config"
	"github.com/dogovor-ai/api/internal/seal"
)

func TestDataKeyRequiredAndDevKeyRefusedWithSecureCookies(t *testing.T) {
	if _, err := dataCipher(config.Config{}); err == nil || !strings.Contains(err.Error(), "DATA_KEY") {
		t.Fatalf("missing key: %v", err)
	}
	if _, err := dataCipher(config.Config{DataKey: seal.DevDataKey, CookieSecure: true}); err == nil || !strings.Contains(err.Error(), "development key") {
		t.Fatalf("dev key in production: %v", err)
	}
	if _, err := dataCipher(config.Config{DataKey: seal.DevDataKey}); err != nil {
		t.Fatalf("dev key locally: %v", err)
	}
	if _, err := dataCipher(config.Config{DataKey: seal.DevDataKey, MFAKey: seal.DevDataKey}); err == nil {
		t.Fatal("DATA_KEY equal to MFA_KEY accepted")
	}
}

func TestCardSavedThroughAPIIsEncrypted(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	c.register()
	r := c.do("POST", "/parties", map[string]any{"kind": "person", "title": "Петров", "data": map[string]string{"passport": "4510 246813"}})
	if r.Code != 201 && r.Code != 200 {
		t.Fatalf("create card: %d %s", r.Code, r.Body)
	}
	var created struct{ Party struct{ ID string } }
	r.JSON(t, &created)
	var txt string
	if err := s.DB.QueryRow(context.Background(), `SELECT row_to_json(p)::text FROM parties p WHERE id = $1`, created.Party.ID).Scan(&txt); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(txt, "246813") {
		t.Fatalf("plaintext passport in the database: %s", txt)
	}
	if r := c.do("GET", "/parties", nil); !strings.Contains(r.Body, "4510 246813") {
		t.Fatalf("card not readable: %s", r.Body)
	}
}
