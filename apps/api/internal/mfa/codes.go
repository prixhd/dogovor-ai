package mfa

import (
	"crypto/rand"
	"crypto/sha256"
	"strings"
)

const backupCount = 10

// NewBackupCodes returns ten single-use codes (10 base32 characters, 50 bits
// each) and their hashes for storage. Plain codes are shown once.
func NewBackupCodes() (plain []string, hashes [][]byte) {
	seen := map[string]bool{}
	for len(plain) < backupCount {
		b := make([]byte, 7)
		if _, err := rand.Read(b); err != nil {
			panic(err)
		}
		c := b32.EncodeToString(b)[:10]
		if seen[c] {
			continue
		}
		seen[c] = true
		plain = append(plain, c)
		hashes = append(hashes, HashBackupCode(c))
	}
	return plain, hashes
}

// NormalizeBackupCode accepts the code as people type it: any case, with
// spaces or dashes.
func NormalizeBackupCode(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' {
			return -1
		}
		return r
	}, strings.ToUpper(strings.TrimSpace(s)))
}

// HashBackupCode is the stored form. A fast hash is enough: codes carry 50
// random bits and attempts are rate limited.
func HashBackupCode(s string) []byte {
	h := sha256.Sum256([]byte(NormalizeBackupCode(s)))
	return h[:]
}
