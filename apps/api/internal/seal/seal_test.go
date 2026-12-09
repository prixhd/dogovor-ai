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

// legacySeal writes the format used before key versions: nonce || ciphertext.
func legacySeal(t *testing.T, b *Box, p, aad []byte) []byte {
	t.Helper()
	k := b.keys[b.current]
	nonce := make([]byte, k.NonceSize())
	_, _ = rand.Read(nonce)
	return k.Seal(nonce, nonce, p, aad)
}

func TestSealCarriesKeyVersion(t *testing.T) {
	b, _ := New(key(t), "purpose-a")
	c, err := b.Seal([]byte("x"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if c[0] != CurrentVersion {
		t.Fatalf("first byte %d, want key version %d", c[0], CurrentVersion)
	}
}

func TestOpenLegacyFormat(t *testing.T) {
	b, _ := New(key(t), "purpose-a")
	// Many values, so some random nonces start with the version byte.
	for i := 0; i < 600; i++ {
		c := legacySeal(t, b, []byte("old row"), []byte("aad"))
		p, err := b.Open(c, []byte("aad"))
		if err != nil || string(p) != "old row" {
			t.Fatalf("legacy value %d: %q %v", i, p, err)
		}
		if _, err := b.Open(c, []byte("other")); err == nil {
			t.Fatal("legacy value opened with another aad")
		}
	}
}

func TestOldKeyStillOpens(t *testing.T) {
	oldMaster, newMaster := key(t), key(t)
	old, _ := New(oldMaster, "purpose-a")
	c, _ := old.Seal([]byte("before rotation"), []byte("aad"))
	legacy := legacySeal(t, old, []byte("before versions"), []byte("aad"))

	b, err := NewVersioned(newMaster, 2, "purpose-a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Open(c, []byte("aad")); err == nil {
		t.Fatal("value of key 1 opened without key 1")
	}
	if err := b.AddOldKey(oldMaster, 1); err != nil {
		t.Fatal(err)
	}
	for _, v := range [][]byte{c, legacy} {
		if _, err := b.Open(v, []byte("aad")); err != nil {
			t.Fatalf("old value: %v", err)
		}
	}
	n, _ := b.Seal([]byte("after"), nil)
	if n[0] != 2 {
		t.Fatalf("new value sealed with key %d, want 2", n[0])
	}
	if err := b.AddOldKey(oldMaster, 2); err == nil {
		t.Error("old key took the current key's version")
	}
	if _, err := NewVersioned(newMaster, 0, "purpose-a"); err == nil {
		t.Error("version 0 accepted")
	}
}
