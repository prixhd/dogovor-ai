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

// CurrentVersion is the version of the key in DATA_KEY and MFA_KEY.
const CurrentVersion byte = 1

// legacyVersion is the key of values sealed before versions existed: they
// carry no version byte and were all sealed by the first key.
const legacyVersion byte = 1

// Box seals and opens values with derived keys. Each sealed value starts
// with the version of the key that sealed it, so the master key can be
// replaced later: the new key seals, old keys added by AddOldKey still open.
// It also carries a separate key for keyed hashes (lookups of sealed
// values), derived from the current master key for another purpose, so the
// two never coincide; a new master key means recomputing those hashes.
type Box struct {
	purpose string
	keys    map[byte]cipher.AEAD
	current byte
	index   []byte
}

// New prepares a box whose master key is version CurrentVersion.
func New(master []byte, purpose string) (*Box, error) {
	return NewVersioned(master, CurrentVersion, purpose)
}

// NewVersioned prepares a box whose master key has the given version (1-255).
func NewVersioned(master []byte, version byte, purpose string) (*Box, error) {
	if version == 0 {
		return nil, errors.New("seal: key version must be 1-255")
	}
	aead, err := newAEAD(master, purpose)
	if err != nil {
		return nil, err
	}
	index, err := Derive(master, purpose+" | lookup index")
	if err != nil {
		return nil, err
	}
	return &Box{purpose: purpose, keys: map[byte]cipher.AEAD{version: aead}, current: version, index: index}, nil
}

// AddOldKey lets the box open values sealed under a previous master key;
// new values are still sealed with the current one.
func (b *Box) AddOldKey(master []byte, version byte) error {
	if version == 0 {
		return errors.New("seal: key version must be 1-255")
	}
	if _, ok := b.keys[version]; ok {
		return fmt.Errorf("seal: key version %d is already set", version)
	}
	aead, err := newAEAD(master, b.purpose)
	if err != nil {
		return err
	}
	b.keys[version] = aead
	return nil
}

func newAEAD(master []byte, purpose string) (cipher.AEAD, error) {
	key, err := Derive(master, purpose)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// IndexKey is the key for keyed hashes of values sealed by this box.
func (b *Box) IndexKey() []byte { return b.index }

// Seal returns version || nonce || ciphertext. aad (associated data) is not
// stored but must match on Open: it binds the value to its owner and place.
func (b *Box) Seal(p, aad []byte) ([]byte, error) {
	k := b.keys[b.current]
	out := make([]byte, 1+k.NonceSize(), 1+k.NonceSize()+len(p)+k.Overhead())
	out[0] = b.current
	nonce := out[1:]
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return k.Seal(out, nonce, p, aad), nil
}

// Open reverses Seal; it fails on a wrong key, wrong aad or tampered data.
// A value without a version byte (sealed before versions) opens with key
// legacyVersion. Its first nonce byte may look like a version, so a failed
// versioned open falls back to that format; GCM authentication rejects the
// wrong reading either way.
func (b *Box) Open(c, aad []byte) ([]byte, error) {
	err := errors.New("seal: no key opens this value")
	if len(c) > 0 {
		if k, ok := b.keys[c[0]]; ok {
			var p []byte
			if p, err = open(k, c[1:], aad); err == nil {
				return p, nil
			}
		}
	}
	if k, ok := b.keys[legacyVersion]; ok {
		if p, lerr := open(k, c, aad); lerr == nil {
			return p, nil
		}
	}
	return nil, err
}

func open(k cipher.AEAD, c, aad []byte) ([]byte, error) {
	n := k.NonceSize()
	if len(c) < n+k.Overhead() {
		return nil, errors.New("ciphertext too short")
	}
	return k.Open(nil, c[:n], c[n:], aad)
}
