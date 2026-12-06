// Package validate checks Russian requisites (INN, OGRN, BIK, account).
package validate

import (
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"
)

func digits(s string, n ...int) ([]int, error) {
	s = strings.TrimSpace(s)
	out := make([]int, 0, len(s))
	for _, c := range s {
		if c < '0' || c > '9' {
			return nil, errors.New("допустимы только цифры")
		}
		out = append(out, int(c-'0'))
	}
	for _, l := range n {
		if len(out) == l {
			return out, nil
		}
	}
	return nil, errors.New("неверная длина")
}

// allZero reports a number made only of zeros: it passes the checksums but
// is never a real requisite.
func allZero(d []int) bool {
	for _, x := range d {
		if x != 0 {
			return false
		}
	}
	return true
}

func weighted(d []int, w []int) int {
	sum := 0
	for i, k := range w {
		sum += d[i] * k
	}
	return sum % 11 % 10
}

// INN validates a 10-digit (company) or 12-digit (person/IP) taxpayer number.
func INN(s string) error {
	d, err := digits(s, 10, 12)
	if err != nil {
		return errors.New("ИНН должен содержать 10 или 12 цифр")
	}
	if allZero(d) {
		return errors.New("неверный ИНН")
	}
	if len(d) == 10 {
		if weighted(d, []int{2, 4, 10, 3, 5, 9, 4, 6, 8}) != d[9] {
			return errors.New("неверная контрольная сумма ИНН")
		}
		return nil
	}
	if weighted(d, []int{7, 2, 4, 10, 3, 5, 9, 4, 6, 8}) != d[10] ||
		weighted(d, []int{3, 7, 2, 4, 10, 3, 5, 9, 4, 6, 8}) != d[11] {
		return errors.New("неверная контрольная сумма ИНН")
	}
	return nil
}

// OGRN validates a 13-digit OGRN or 15-digit OGRNIP.
func OGRN(s string) error {
	d, err := digits(s, 13, 15)
	if err != nil {
		return errors.New("ОГРН содержит 13 цифр, ОГРНИП 15 цифр")
	}
	if allZero(d) {
		return errors.New("неверный ОГРН")
	}
	var n, mod int64
	for _, x := range d[:len(d)-1] {
		n = n*10 + int64(x)
	}
	if len(d) == 13 {
		mod = n % 11 % 10
	} else {
		mod = n % 13 % 10
	}
	if int(mod) != d[len(d)-1] {
		return errors.New("неверная контрольная цифра ОГРН")
	}
	return nil
}

// BIK validates a Russian bank identifier code (9 digits starting with 04).
func BIK(s string) error {
	d, err := digits(s, 9)
	if err != nil || d[0] != 0 || d[1] != 4 {
		return errors.New("БИК: 9 цифр, начинается с 04")
	}
	return nil
}

// Account validates a 20-digit settlement account against the bank BIK.
func Account(acc, bik string) error {
	d, err := digits(acc, 20)
	if err != nil {
		return errors.New("расчётный счёт должен содержать 20 цифр")
	}
	b, err := digits(bik, 9)
	if err != nil {
		return nil // BIK checked separately
	}
	full := append(append([]int{}, b[6:]...), d...)
	w := []int{7, 1, 3}
	sum := 0
	for i, x := range full {
		sum += x * w[i%3] % 10
	}
	if sum%10 != 0 {
		return errors.New("счёт не соответствует БИК")
	}
	return nil
}

// Email performs a basic address syntax check.
func Email(s string) error {
	a, err := mail.ParseAddress(strings.TrimSpace(s))
	if err != nil || a.Address != strings.TrimSpace(s) || !strings.Contains(a.Address, ".") {
		return errors.New("неверный адрес почты")
	}
	return nil
}

// Phone accepts Russian numbers with 10-11 digits in any common format.
func Phone(s string) error {
	n := 0
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
			n++
		// No-break spaces arrive with numbers copied from sites and messengers.
		case strings.ContainsRune("+()- \u00a0\u202f", c):
		default:
			return errors.New("неверный номер телефона")
		}
	}
	if n < 10 || n > 11 {
		return errors.New("неверный номер телефона")
	}
	return nil
}

// kppRe: 4 digits of the tax office, 2 digits or capital Latin letters of
// the reason (letters allowed since 2013), 3 digits of the number.
var kppRe = regexp.MustCompile(`^[0-9]{4}[0-9A-Z]{2}[0-9]{3}$`)

// KPP validates a 9-character tax registration reason code.
func KPP(s string) error {
	if !kppRe.MatchString(strings.TrimSpace(s)) {
		return errors.New("КПП: 9 знаков, например 773601001")
	}
	return nil
}

// Passport validates the series and number of a passport of the Russian
// Federation: 10 digits; spaces and «№» between them are ignored.
func Passport(s string) error {
	clean := strings.NewReplacer(" ", "", "\u00a0", "", "№", "").Replace(strings.TrimSpace(s))
	d, err := digits(clean, 10)
	if err != nil || allZero(d) {
		return errors.New("паспорт РФ: 4 цифры серии и 6 цифр номера, например 4510 123456")
	}
	return nil
}

// BirthDate validates an ISO date (YYYY-MM-DD) from 1900-01-01 to today.
func BirthDate(s string, now time.Time) error {
	d, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	if err != nil {
		return errors.New("неверная дата рождения")
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if d.Year() < 1900 || d.After(today) {
		return errors.New("дата рождения: с 01.01.1900 по сегодня")
	}
	return nil
}
