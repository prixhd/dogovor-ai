package mfa

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

var rfcSecret = []byte("12345678901234567890")

func TestCodeRFC6238Vectors(t *testing.T) {
	cases := []struct {
		unix int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
		{20000000000, "353130"},
	}
	for _, c := range cases {
		if got := Code(rfcSecret, Step(time.Unix(c.unix, 0))); got != c.want {
			t.Errorf("t=%d: got %s, want %s", c.unix, got, c.want)
		}
	}
}

func TestVerifyWindowAndReplay(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	s := Step(now)
	code := Code(rfcSecret, s)
	for _, d := range []int64{-1, 0, 1} {
		at := now.Add(time.Duration(d*30) * time.Second)
		step, ok := Verify(rfcSecret, code, at, 0)
		if !ok || step != s {
			t.Errorf("offset %d: ok=%v step=%d", d, ok, step)
		}
	}
	if _, ok := Verify(rfcSecret, code, now.Add(60*time.Second), 0); ok {
		t.Error("code two steps old must be rejected")
	}
	if _, ok := Verify(rfcSecret, code, now, s); ok {
		t.Error("already used step must be rejected")
	}
}

func TestVerifyRejectsMalformed(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	for _, c := range []string{"", "12345", "abcdef", "1234567", " 12345"} {
		if _, ok := Verify(rfcSecret, c, now, 0); ok {
			t.Errorf("%q accepted", c)
		}
	}
}

func testKey() string {
	k := make([]byte, 32)
	_, _ = rand.Read(k)
	return base64.StdEncoding.EncodeToString(k)
}

func TestSealRoundTrip(t *testing.T) {
	s, err := NewSealer(testKey())
	if err != nil {
		t.Fatal(err)
	}
	secret := NewSecret()
	if len(secret) != 20 {
		t.Fatalf("secret length %d", len(secret))
	}
	c, err := s.Seal(secret, []byte("user-1"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(c, secret) {
		t.Fatal("ciphertext contains plaintext")
	}
	p, err := s.Open(c, []byte("user-1"))
	if err != nil || !bytes.Equal(p, secret) {
		t.Fatalf("open: %v", err)
	}
	if _, err := s.Open(c, []byte("user-2")); err == nil {
		t.Fatal("secret opened for another user")
	}
}

func TestOpenWithOtherKeyFails(t *testing.T) {
	a, _ := NewSealer(testKey())
	b, _ := NewSealer(testKey())
	c, _ := a.Seal([]byte("secret"), nil)
	if _, err := b.Open(c, nil); err == nil {
		t.Fatal("other key opened the ciphertext")
	}
	if _, err := a.Open([]byte{1, 2}, nil); err == nil {
		t.Fatal("short ciphertext accepted")
	}
}

func TestNewSealerRejectsBadKey(t *testing.T) {
	short := base64.StdEncoding.EncodeToString(make([]byte, 16))
	for _, k := range []string{"", "not base64!", short} {
		if _, err := NewSealer(k); err == nil {
			t.Errorf("key %q accepted", k)
		}
	}
	if _, err := NewSealer(DevKey); err != nil {
		t.Fatalf("dev key must be a valid key: %v", err)
	}
}

func TestBackupCodes(t *testing.T) {
	plain := NewBackupCodes()
	if len(plain) != 10 {
		t.Fatalf("got %d codes", len(plain))
	}
	seen := map[string]bool{}
	for _, c := range plain {
		if len(c) != 10 || strings.ContainsAny(c, "ILOU") || strings.ToUpper(c) != c || seen[c] {
			t.Fatalf("bad or duplicate code %q", c)
		}
		seen[c] = true
	}
}

func TestBackupHash(t *testing.T) {
	s, _ := NewSealer(testKey())
	other, _ := NewSealer(testKey())
	user := []byte("user-1")
	h := s.BackupHash(user, "AB01C-DE1F0")
	for _, typed := range []string{"ab01c-de1f0", " AB01CDE1F0 ", "aboic de1fo", "ABOlC-DELFO"} {
		if !bytes.Equal(s.BackupHash(user, typed), h) {
			t.Errorf("%q does not match", typed)
		}
	}
	if bytes.Equal(s.BackupHash([]byte("user-2"), "AB01CDE1F0"), h) {
		t.Error("hash not bound to the user")
	}
	if bytes.Equal(other.BackupHash(user, "AB01CDE1F0"), h) {
		t.Error("hash not bound to the key")
	}
}

func TestOTPAuthURL(t *testing.T) {
	secret := NewSecret()
	u := OTPAuthURL(secret, "a@b.ru", "договор.ai")
	for _, part := range []string{
		"otpauth://totp/",
		"secret=" + EncodeSecret(secret),
		"issuer=%D0%B4%D0%BE%D0%B3%D0%BE%D0%B2%D0%BE%D1%80.ai",
		"period=30",
		"digits=6",
		"algorithm=SHA1",
	} {
		if !strings.Contains(u, part) {
			t.Errorf("%s: missing %s", u, part)
		}
	}
	if strings.Contains(EncodeSecret(secret), "=") {
		t.Error("secret must be unpadded base32")
	}
}

// TestStoredValuesStillOpen pins values written by the current key
// derivation: a change that would orphan every stored secret or backup code
// fails here.
func TestStoredValuesStillOpen(t *testing.T) {
	s, err := NewSealer("Z29sZGVuLWtleS1mb3ItbWZhLXZlY3RvcnMtMzJiISE=")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := hex.DecodeString("3c6d61ced40b651d1d11c5639afe45e5cfd777e460fcf57f219b7bac706e857ee62f006cc2673088a3a64cdf375c3dfc49b349")
	p, err := s.Open(c, []byte("user-golden"))
	if err != nil || string(p) != "JBSWY3DPEHPK3PXP-secret" {
		t.Fatalf("stored secret no longer opens: %v", err)
	}
	if got := hex.EncodeToString(s.BackupHash([]byte("user-golden"), "AB01C-DE1F0")); got != "b23dd8e89c3fb00352219ebfb0fa41b943c448dc6a3752ca93bc531c9f12a347" {
		t.Fatalf("backup code hash changed: %s", got)
	}
}
