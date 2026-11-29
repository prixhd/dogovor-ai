// Package mfa implements time-based one-time codes (RFC 6238), sealing of
// their secrets at rest and single-use backup codes.
package mfa

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 default; every authenticator app supports it.
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"time"
)

const (
	period = 30
	digits = 6
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret returns a fresh 160-bit TOTP secret.
func NewSecret() []byte {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return b
}

// EncodeSecret renders a secret the way authenticator apps expect it.
func EncodeSecret(secret []byte) string { return b32.EncodeToString(secret) }

// Step is the RFC 6238 time step for t.
func Step(t time.Time) int64 { return t.Unix() / period }

// Code is the one-time code for a time step (RFC 4226 dynamic truncation).
func Code(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step)) //nolint:gosec // steps are positive
	m := hmac.New(sha1.New, secret)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1_000_000)
}

// Verify accepts a code from the previous, current or next step, but only a
// step later than lastStep, so an intercepted code cannot be replayed.
func Verify(secret []byte, code string, now time.Time, lastStep int64) (int64, bool) {
	if len(code) != digits {
		return 0, false
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	cur := Step(now)
	for s := cur - 1; s <= cur+1; s++ {
		if s > lastStep && subtle.ConstantTimeCompare([]byte(Code(secret, s)), []byte(code)) == 1 {
			return s, true
		}
	}
	return 0, false
}

// OTPAuthURL is the provisioning URI shown as a QR code.
func OTPAuthURL(secret []byte, account, issuer string) string {
	q := url.Values{
		"secret":    {EncodeSecret(secret)},
		"issuer":    {issuer},
		"algorithm": {"SHA1"},
		"digits":    {fmt.Sprint(digits)},
		"period":    {fmt.Sprint(period)},
	}
	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)
	return "otpauth://totp/" + label + "?" + q.Encode()
}
