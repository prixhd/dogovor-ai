// Package seal encrypts data at rest: AES-256-GCM under keys derived (HKDF)
// from a 32-byte master key given in base64 through the environment.
package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
)

// PurposeUserData derives the key for documents and cards (DATA_KEY).
const PurposeUserData = "dogovor-ai user data"

// DevDataKey is the development-only DATA_KEY from the Makefile; the server
// refuses it when cookies are Secure (a real deployment).
const DevDataKey = "ZGV2LW9ubHktZGF0YS1rZXktbmV2ZXItaW4tcHJvZCE="

// MasterKey decodes and checks a base64 key from the environment.
func MasterKey(name, keyB64 string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(keyB64)
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("%s must be 32 bytes encoded as base64", name)
	}
	return key, nil
}

// Derive returns a 32-byte subkey for one purpose, so one master key never
// serves two uses directly.
func Derive(master []byte, purpose string) ([]byte, error) {
	return hkdf.Key(sha256.New, master, nil, purpose, 32)
}

// Box seals and opens values with one derived key. It also carries a
// separate key for keyed hashes (lookups of sealed values), derived from the
// same master key for another purpose, so the two never coincide.
type Box struct {
	aead  cipher.AEAD
	index []byte
}

// New derives the key for purpose and prepares the cipher.
func New(master []byte, purpose string) (*Box, error) {
	key, err := Derive(master, purpose)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	index, err := Derive(master, purpose+" | lookup index")
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead, index: index}, nil
}

// IndexKey is the key for keyed hashes of values sealed by this box.
func (b *Box) IndexKey() []byte { return b.index }

// Seal returns nonce || ciphertext. aad (associated data) is not stored but
// must match on Open: it binds the value to its owner and place.
func (b *Box) Seal(p, aad []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, p, aad), nil
}

// Open reverses Seal; it fails on a wrong key, wrong aad or tampered data.
func (b *Box) Open(c, aad []byte) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(c) < n+b.aead.Overhead() {
		return nil, errors.New("ciphertext too short")
	}
	return b.aead.Open(nil, c[:n], c[n:], aad)
}
