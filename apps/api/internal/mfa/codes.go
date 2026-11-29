package mfa

import (
	"crypto/rand"
	"strings"
)

const backupCount = 10

// backupAlphabet is Crockford base32: no I, L, O or U, so codes survive
// being read aloud or typed with 0/1 for O/I.
const backupAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// NewBackupCodes returns ten distinct single-use codes of 10 characters
// (50 random bits each). They are shown once; store only BackupHash.
func NewBackupCodes() []string {
	seen := map[string]bool{}
	var out []string
	for len(out) < backupCount {
		b := make([]byte, 10)
		if _, err := rand.Read(b); err != nil {
			panic(err)
		}
		for i := range b {
			b[i] = backupAlphabet[b[i]%32] // 256 is a multiple of 32: no bias
		}
		if c := string(b); !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// NormalizeBackupCode accepts the code as people type it: any case, with
// spaces or dashes, and I/L/O for 1/1/0.
func NormalizeBackupCode(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '-':
			return -1
		case 'I', 'L':
			return '1'
		case 'O':
			return '0'
		}
		return r
	}, strings.ToUpper(strings.TrimSpace(s)))
}
