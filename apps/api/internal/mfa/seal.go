package mfa

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

// DevKey is the development-only MFA_KEY from the Makefile. The server
// refuses it when cookies are Secure (a real deployment).
const DevKey = "ZGV2LW9ubHkta2V5LW5ldmVyLXVzZS1pbi1wcm9kISE="

// Sealer encrypts TOTP secrets at rest with AES-256-GCM and keys the
// backup-code hashes; both derive from MFA_KEY.
type Sealer struct {
	aead    cipher.AEAD
	codeKey []byte
}

// NewSealer takes a base64-encoded 32-byte key.
func NewSealer(keyB64 string) (*Sealer, error) {
	key, err := base64.StdEncoding.DecodeString(keyB64)
	if err != nil || len(key) != 32 {
		return nil, errors.New("MFA_KEY must be 32 bytes encoded as base64")
	}
	encKey, err := hkdf.Key(sha256.New, key, nil, "dogovor-ai totp secret", 32)
	if err != nil {
		return nil, err
	}
	codeKey, err := hkdf.Key(sha256.New, key, nil, "dogovor-ai backup codes", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Sealer{aead: aead, codeKey: codeKey}, nil
}

// Seal returns nonce || ciphertext; aad (the user id) binds it to its owner.
func (s *Sealer) Seal(p, aad []byte) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return s.aead.Seal(nonce, nonce, p, aad), nil
}

// Open reverses Seal; it fails on a wrong key, wrong owner or tampered data.
func (s *Sealer) Open(c, aad []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	if len(c) < n+s.aead.Overhead() {
		return nil, errors.New("ciphertext too short")
	}
	return s.aead.Open(nil, c[:n], c[n:], aad)
}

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
