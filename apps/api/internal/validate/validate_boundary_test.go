package validate

import (
	"strings"
	"testing"
	"time"
)

type vcase struct {
	in string
	ok bool
}

func runCases(t *testing.T, name string, fn func(string) error, cases []vcase) {
	t.Helper()
	for _, c := range cases {
		if err := fn(c.in); (err == nil) != c.ok {
			t.Errorf("%s(%q) = %v, want ok=%v", name, c.in, err, c.ok)
		}
	}
}

// Lengths around 10 and 12, surrounding and inner spaces, non-ASCII digits.
func TestINNBoundaries(t *testing.T) {
	runCases(t, "INN", INN, []vcase{
		{"770708389", false},     // 9
		{"7707083893", true},     // 10, valid
		{"77070838930", false},   // 11
		{"500100732259", true},   // 12, valid
		{"5001007322590", false}, // 13
		{" 7707083893 ", true},   // surrounding spaces are trimmed
		{"7707 083893", false},   // inner space
		{"77070838９3", false},    // a full-width digit
		{"٧٧٠٧٠٨٣٨٩٣", false},    // Arabic-Indic digits
		{"0000000000", false},    // zeros pass the checksum but are refused
		{"", false},
		{"   ", false},
		{strings.Repeat("1", 1000), false},
	})
}

func TestOGRNBoundaries(t *testing.T) {
	runCases(t, "OGRN", OGRN, []vcase{
		{"102770013219", false},     // 12
		{"1027700132195", true},     // 13
		{"10277001321950", false},   // 14
		{"304500116000157", true},   // 15 (OGRNIP)
		{"3045001160001570", false}, // 16
		{"1027700132195\n", true},   // trailing newline is trimmed
	})
}

func TestBIKBoundaries(t *testing.T) {
	runCases(t, "BIK", BIK, []vcase{
		{"04452522", false},   // 8
		{"044525225", true},   // 9
		{"0445252250", false}, // 10
		{"034525225", false},  // must start with 04
		{"040000000", true},
	})
}

func TestAccountLength(t *testing.T) {
	// Only the length rule here; the checksum needs a real account.
	for _, n := range []int{19, 21, 0} {
		if Account(strings.Repeat("4", n), "044525225") == nil {
			t.Errorf("account of %d digits accepted", n)
		}
	}
}

// 10..11 digits in any common format; other characters refuse.
func TestPhoneBoundaries(t *testing.T) {
	runCases(t, "Phone", Phone, []vcase{
		{"999123456", false},         // 9 digits
		{"9991234567", true},         // 10
		{"+7 (999) 123-45-67", true}, // 11
		{"+7 (999) 123-45-678", false},
		{"8 999 123 45 67 доб. 1", false},
		{"+7\u00a0999\u00a01234567", true}, // no-break spaces, as copied from sites
		{"+7\u202f999\u202f1234567", true},
		{"+7\t999\t1234567", false},
		{"", false},
	})
}

func TestEmailBoundaries(t *testing.T) {
	local64 := strings.Repeat("a", 64)
	runCases(t, "Email", Email, []vcase{
		{"a@b.ru", true},
		{" a@b.ru ", true},
		{"a@b", false}, // needs a dot
		{"a@@b.ru", false},
		{"a b@c.ru", false},
		{"Иван <a@b.ru>", false}, // a display name is not an address
		{local64 + "@b.ru", true},
		{"a@b.ru<script>", false},
		{"почта@пример.рф", true}, // syntax is fine; sign-up refuses non-ASCII separately
	})
}

func TestZeroRequisitesRefused(t *testing.T) {
	for _, s := range []string{"0000000000", "000000000000"} {
		if INN(s) == nil {
			t.Errorf("INN(%s) accepted", s)
		}
	}
	for _, s := range []string{"0000000000000", "000000000000000"} {
		if OGRN(s) == nil {
			t.Errorf("OGRN(%s) accepted", s)
		}
	}
}

// KPP: 9 characters, 4 digits (tax office), 2 digits or capital Latin
// letters (reason), 3 digits.
func TestKPPBoundaries(t *testing.T) {
	runCases(t, "KPP", KPP, []vcase{
		{"77360100", false},   // 8
		{"773601001", true},   // 9
		{"7736010010", false}, // 10
		{"7736AB001", true},   // letters in the reason part
		{"7736ab001", false},  // lower case
		{"77A601001", false},  // a letter in the office part
		{" 773601001 ", true},
		{"7736 01001", false},
		{"773601001\u200b", false},
		{"", false},
	})
}

// Passport of the Russian Federation: 4 digits of the series and 6 of the
// number; spaces and a «№» between them are fine.
func TestPassportBoundaries(t *testing.T) {
	runCases(t, "Passport", Passport, []vcase{
		{"4510 12345", false},   // 9 digits
		{"4510 123456", true},   // 10
		{"4510123456", true},    // no space
		{"45 10 123456", true},  // series as printed
		{"4510 № 123456", true}, // with the number sign
		{"4510 1234567", false}, // 11
		{"AB 1234567", false},   // a foreign passport
		{"4510-123456", false},  // a dash is not a separator here
		{"0000 000000", false},  // zeros
		{"", false},
	})
}

// Birth date: an existing ISO date from 1900-01-01 to today.
func TestBirthDateBoundaries(t *testing.T) {
	today := time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)
	check := func(s string) error { return BirthDate(s, today) }
	runCases(t, "BirthDate", check, []vcase{
		{"1899-12-31", false}, // min-1
		{"1900-01-01", true},  // min
		{"1900-01-02", true},  // min+1
		{"2000-02-29", true},
		{"2001-02-29", false}, // no such day
		{"2026-12-05", true},  // max-1
		{"2026-12-06", true},  // today
		{"2026-12-07", false}, // tomorrow
		{"06.12.1990", false}, // the form sends ISO dates
		{"1990-13-01", false},
		{"", false},
	})
}
