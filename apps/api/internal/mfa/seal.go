package mfa

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
)

// Sealer encrypts TOTP secrets at rest with AES-256-GCM.
type Sealer struct{ aead cipher.AEAD }

// NewSealer takes a base64-encoded 32-byte key.
func NewSealer(keyB64 string) (*Sealer, error) {
	key, err := base64.StdEncoding.DecodeString(keyB64)
	if err != nil || len(key) != 32 {
		return nil, errors.New("MFA_KEY must be 32 bytes encoded as base64")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Sealer{aead}, nil
}

// Seal returns nonce || ciphertext.
func (s *Sealer) Seal(p []byte) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return s.aead.Seal(nonce, nonce, p, nil), nil
}

// Open reverses Seal; it fails on a wrong key or tampered data.
func (s *Sealer) Open(c []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	if len(c) < n+s.aead.Overhead() {
		return nil, errors.New("ciphertext too short")
	}
	return s.aead.Open(nil, c[:n], c[n:], nil)
}
