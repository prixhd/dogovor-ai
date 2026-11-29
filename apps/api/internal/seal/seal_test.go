package seal

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"testing"
)

func key(t *testing.T) []byte {
	t.Helper()
	k := make([]byte, 32)
	_, _ = rand.Read(k)
	m, err := MasterKey("TEST_KEY", base64.StdEncoding.EncodeToString(k))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMasterKeyValidation(t *testing.T) {
	for _, k := range []string{"", "not base64!", base64.StdEncoding.EncodeToString(make([]byte, 16))} {
		if _, err := MasterKey("DATA_KEY", k); err == nil {
			t.Errorf("%q accepted", k)
		}
	}
}

func TestSealOpen(t *testing.T) {
	m := key(t)
	b, _ := New(m, "purpose-a")
	c, err := b.Seal([]byte(`{"passport":"4510 123456"}`), []byte("owner-1|documents.data"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(c, []byte("123456")) {
		t.Fatal("plaintext visible")
	}
	p, err := b.Open(c, []byte("owner-1|documents.data"))
	if err != nil || string(p) != `{"passport":"4510 123456"}` {
		t.Fatalf("open: %s %v", p, err)
	}
	for _, aad := range []string{"owner-2|documents.data", "owner-1|parties.data"} {
		if _, err := b.Open(c, []byte(aad)); err == nil {
			t.Errorf("opened with aad %q", aad)
		}
	}
	other, _ := New(m, "purpose-b")
	if _, err := other.Open(c, []byte("owner-1|documents.data")); err == nil {
		t.Error("another purpose opened the value")
	}
	c[len(c)-1] ^= 1
	if _, err := b.Open(c, []byte("owner-1|documents.data")); err == nil {
		t.Error("tampered value opened")
	}
}
