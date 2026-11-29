package mfa

import (
	"crypto/hmac"
	"crypto/sha256"

	"github.com/dogovor-ai/api/internal/seal"
)

// DevKey is the development-only MFA_KEY from the Makefile. The server
// refuses it when cookies are Secure (a real deployment).
const DevKey = "ZGV2LW9ubHkta2V5LW5ldmVyLXVzZS1pbi1wcm9kISE="

// Sealer encrypts TOTP secrets at rest and keys the backup-code hashes;
// both derive from MFA_KEY.
type Sealer struct {
	box     *seal.Box
	codeKey []byte
}

// NewSealer takes a base64-encoded 32-byte key.
func NewSealer(keyB64 string) (*Sealer, error) {
	master, err := seal.MasterKey("MFA_KEY", keyB64)
	if err != nil {
		return nil, err
	}
	box, err := seal.New(master, "dogovor-ai totp secret")
	if err != nil {
		return nil, err
	}
	codeKey, err := seal.Derive(master, "dogovor-ai backup codes")
	if err != nil {
		return nil, err
	}
	return &Sealer{box: box, codeKey: codeKey}, nil
}

// Seal encrypts a secret; aad (the user id) binds it to its owner.
func (s *Sealer) Seal(p, aad []byte) ([]byte, error) { return s.box.Seal(p, aad) }

// Open reverses Seal; it fails on a wrong key, wrong owner or tampered data.
func (s *Sealer) Open(c, aad []byte) ([]byte, error) { return s.box.Open(c, aad) }

// BackupHash is the stored form of a backup code: HMAC-SHA256 under a key
// derived from MFA_KEY, over the user id and the normalised code. A database
// dump alone does not allow brute-forcing the codes.
func (s *Sealer) BackupHash(user []byte, code string) []byte {
	m := hmac.New(sha256.New, s.codeKey)
	m.Write(user)
	m.Write([]byte{0})
	m.Write([]byte(NormalizeBackupCode(code)))
	return m.Sum(nil)
}
