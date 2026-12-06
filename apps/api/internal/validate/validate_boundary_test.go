package validate

import (
	"strings"
	"testing"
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
		{"0000000000", true},     // zeros pass the checksum (format only)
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
		{"+7\u00a0999\u00a01234567", false}, // a no-break space is not in the allowed set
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
