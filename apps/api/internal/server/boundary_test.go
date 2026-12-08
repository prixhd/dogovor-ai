package server

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// QA boundary tables for user input (docs/qa-test-matrix.md). Pure helpers
// first, then the same limits through HTTP where the handler adds its own.

// cleanMessage: support and lawyer messages, 1..2000 runes after dropping
// control characters (line breaks stay, tabs become spaces) and trimming.
func TestCleanMessageBoundaries(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		ok    bool
		runes int // expected length of the cleaned text when ok
	}{
		{"empty", "", false, 0},
		{"spaces only", "     ", false, 0},
		{"newlines only", "\n\n\n", false, 0},
		{"control chars only", "\x00\x07\x1b", false, 0},
		{"one char", "а", true, 1},
		{"1999 (max-1)", strings.Repeat("ж", 1999), true, 1999},
		{"2000 (max)", strings.Repeat("ж", 2000), true, 2000},
		{"2001 (max+1)", strings.Repeat("ж", 2001), false, 0},
		{"2000 emoji (8000 bytes)", strings.Repeat("😀", 2000), true, 2000},
		{"2001 emoji", strings.Repeat("😀", 2001), false, 0},
		{"2000 + spaces around", "  " + strings.Repeat("a", 2000) + "  ", true, 2000},
		{"2000 + control chars", strings.Repeat("a", 2000) + "\x07\x07", true, 2000},
		{"tab becomes a space", "a\tb", true, 3},
		{"line breaks kept", "a\nb", true, 3},
		{"html kept as text", "<b>x</b>", true, 8},
		{"invisible chars only", "\u200b\ufeff\u200b", false, 0},
		{"invisible and spaces", " \u200b \u2060 ", false, 0},
		{"emoji joined by ZWJ kept", "👨\u200d👩", true, 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := cleanMessage(c.in)
			if (err == nil) != c.ok {
				t.Fatalf("cleanMessage: err=%v, want ok=%v", err, c.ok)
			}
			if c.ok && utf8.RuneCountInString(out) != c.runes {
				t.Fatalf("cleaned length %d, want %d", utf8.RuneCountInString(out), c.runes)
			}
		})
	}
}

// The support handler's lower bound is 10 runes on top of cleanMessage.
func TestSupportMessageMinimum(t *testing.T) {
	for n, ok := range map[int]bool{9: false, 10: true, 11: true} {
		msg, err := cleanMessage(strings.Repeat("я", n))
		if got := err == nil && utf8.RuneCountInString(msg) >= supportMessageMin; got != ok {
			t.Errorf("%d runes: accepted=%v, want %v", n, got, ok)
		}
	}
	// Control characters do not count toward the minimum.
	msg, _ := cleanMessage("123456789\x07")
	if utf8.RuneCountInString(msg) >= supportMessageMin {
		t.Error("a control character counted toward the 10-character minimum")
	}
}

// validEmail (sign-up, password reset): ASCII only, at most 254 characters.
func TestValidEmailBoundaries(t *testing.T) {
	local := strings.Repeat("a", 64)
	at := func(total int) string { // an address of exactly `total` characters
		domain := strings.Repeat("b", total-len(local)-1-3) + ".ru"
		return local + "@" + domain
	}
	cases := []struct {
		in string
		ok bool
	}{
		{"", false},
		{"a@b.ru", true},
		{" a@b.ru ", true},
		{"a@b", false},
		{at(253), true},
		{at(254), true},
		{at(255), false},
		{"почта@пример.рф", false},
		{"ivan@пример.рф", false},
		{"a@b.ru\u200b", false}, // zero-width space
		{"a@b.ru<script>", false},
	}
	for _, c := range cases {
		if got := validEmail(c.in); got != c.ok {
			t.Errorf("validEmail(%d chars %q…) = %v, want %v", len(c.in), c.in[:min(len(c.in), 12)], got, c.ok)
		}
	}
}

// Support's guest email: its own simpler pattern, also capped at 254.
// The guest address follows the sign-up rule: .рф is refused (mail there
// cannot be delivered yet), as for sign-up.
func TestSupportEmailFormat(t *testing.T) {
	for in, ok := range map[string]bool{"a@b.ru": true, "a@b": false, "a b@c.ru": false, "@b.ru": false, "a@b.": false, "a,b@c.d": false, "почта@пример.рф": false} {
		if validEmail(in) != ok {
			t.Errorf("validEmail(%q) != %v", in, ok)
		}
	}
}

// validateParty: every value ≤500 runes, the title ≤200, INN length by kind.
func TestValidatePartyBoundaries(t *testing.T) {
	cases := []struct {
		name    string
		req     partyReq
		errKeys []string
	}{
		{"name 500 runes", partyReq{Kind: "person", Data: map[string]string{"name": strings.Repeat("Ж", 500)}}, []string{"title"}},
		{"name 501 runes", partyReq{Kind: "person", Data: map[string]string{"name": strings.Repeat("Ж", 501)}}, []string{"name"}},
		{"name 200 runes (title max)", partyReq{Kind: "person", Data: map[string]string{"name": strings.Repeat("Ж", 200)}}, nil},
		{"name 201 runes (title max+1)", partyReq{Kind: "person", Data: map[string]string{"name": strings.Repeat("Ж", 201)}}, []string{"title"}},
		{"short_name is the title", partyReq{Kind: "org", Data: map[string]string{"name": strings.Repeat("Ж", 300), "short_name": "ООО «Ж»"}}, nil},
		{"whitespace-only name", partyReq{Kind: "person", Data: map[string]string{"name": "   "}}, []string{"name"}},
		{"unknown kind", partyReq{Kind: "alien", Data: map[string]string{"name": "x"}}, []string{"kind"}},
		{"org with a 12-digit INN", partyReq{Kind: "org", Data: map[string]string{"name": "ООО", "inn": "500100732259"}}, []string{"inn"}},
		{"person with a 10-digit INN", partyReq{Kind: "person", Data: map[string]string{"name": "Иван", "inn": "7707083893"}}, []string{"inn"}},
		{"org INN 10, valid", partyReq{Kind: "org", Data: map[string]string{"name": "ООО", "inn": "7707083893"}}, nil},
		{"unknown key dropped", partyReq{Kind: "person", Data: map[string]string{"name": "Иван", "is_admin": "true"}}, nil},
		{"emoji and html kept", partyReq{Kind: "person", Data: map[string]string{"name": "Иван 👋 <b>"}}, nil},
		{"phone 9 digits", partyReq{Kind: "person", Data: map[string]string{"name": "Иван", "phone": "999123456"}}, []string{"phone"}},
		{"bad email", partyReq{Kind: "person", Data: map[string]string{"name": "Иван", "email": "a@b"}}, []string{"email"}},
		{"passport 10 digits", partyReq{Kind: "person", Data: map[string]string{"name": "Иван", "passport": "4510 123456"}}, nil},
		{"passport 9 digits", partyReq{Kind: "person", Data: map[string]string{"name": "Иван", "passport": "4510 12345"}}, []string{"passport"}},
		{"kpp 9", partyReq{Kind: "org", Data: map[string]string{"name": "ООО", "kpp": "773601001"}}, nil},
		{"kpp 8", partyReq{Kind: "org", Data: map[string]string{"name": "ООО", "kpp": "77360100"}}, []string{"kpp"}},
		{"birth date in the future", partyReq{Kind: "person", Data: map[string]string{"name": "Иван", "birth_date": "2999-01-01"}}, []string{"birth_date"}},
		{"birth date as text", partyReq{Kind: "person", Data: map[string]string{"name": "Иван", "birth_date": "вчера"}}, []string{"birth_date"}},
		{"birth date ok", partyReq{Kind: "person", Data: map[string]string{"name": "Иван", "birth_date": "1990-05-17"}}, nil},
		{"zero INN", partyReq{Kind: "org", Data: map[string]string{"name": "ООО", "inn": "0000000000"}}, []string{"inn"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := c.req
			errs := validateParty(&req, nil)
			if len(errs) != len(c.errKeys) {
				t.Fatalf("errors %v, want keys %v", errs, c.errKeys)
			}
			for _, k := range c.errKeys {
				if errs[k] == "" {
					t.Fatalf("errors %v, want key %q", errs, k)
				}
			}
			if _, ok := req.Data["is_admin"]; ok {
				t.Fatal("a key outside the whitelist was kept")
			}
		})
	}
}

// A foreign identity document is free text; the RF passport rule applies only
// while the «foreign document» flag is off. The flag keeps only "true".
func TestValidatePartyForeignDocument(t *testing.T) {
	cases := []struct {
		name    string
		data    map[string]string
		errKeys []string
		flag    string
	}{
		{"foreign passport with the flag", map[string]string{"name": "John Smith", "passport": "AB 1234567, выдан 01.02.2020", "passport_foreign": "true"}, nil, "true"},
		{"foreign passport without the flag", map[string]string{"name": "John Smith", "passport": "AB 1234567"}, []string{"passport"}, ""},
		{"flag other than true is dropped", map[string]string{"name": "John Smith", "passport": "AB 1234567", "passport_foreign": "yes"}, []string{"passport"}, ""},
		{"flag still limits length", map[string]string{"name": "John Smith", "passport": strings.Repeat("Ж", 501), "passport_foreign": "true"}, []string{"passport"}, "true"},
		{"flag on an org is dropped", map[string]string{"name": "ООО", "passport_foreign": "true"}, nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			kind := "person"
			if c.data["name"] == "ООО" {
				kind = "org"
			}
			req := partyReq{Kind: kind, Data: c.data}
			errs := validateParty(&req, nil)
			if len(errs) != len(c.errKeys) || (len(c.errKeys) == 1 && errs[c.errKeys[0]] == "") {
				t.Fatalf("errors %v, want keys %v", errs, c.errKeys)
			}
			if len(errs) == 0 && req.Data["passport_foreign"] != c.flag {
				t.Fatalf("flag = %q, want %q", req.Data["passport_foreign"], c.flag)
			}
		})
	}
}

// Cards saved before the KPP, passport and birth date rules keep their old
// values: a value equal to the stored one is not checked again; a changed or
// new one is. Switching the foreign flag off re-checks the passport.
func TestValidatePartyUnchangedLegacyValues(t *testing.T) {
	prevPerson := map[string]string{"name": "Иван", "passport": "45 10 12345", "birth_date": "01.02.1990"}
	prevOrg := map[string]string{"name": "ООО", "kpp": "7736-01-001"}
	cases := []struct {
		name    string
		kind    string
		data    map[string]string
		prev    map[string]string
		errKeys []string
	}{
		{"person unchanged, other field edited", "person", map[string]string{"name": "Иван Петров", "passport": "45 10 12345", "birth_date": "01.02.1990"}, prevPerson, nil},
		{"surrounding spaces do not count as a change", "person", map[string]string{"name": "Иван", "passport": " 45 10 12345 ", "birth_date": "01.02.1990"}, prevPerson, nil},
		{"passport changed to another invalid", "person", map[string]string{"name": "Иван", "passport": "45 10 1234", "birth_date": "01.02.1990"}, prevPerson, []string{"passport"}},
		{"birth date changed to another invalid", "person", map[string]string{"name": "Иван", "passport": "45 10 12345", "birth_date": "02.02.1990"}, prevPerson, []string{"birth_date"}},
		{"org kpp unchanged", "org", map[string]string{"name": "ООО «Новое»", "kpp": "7736-01-001"}, prevOrg, nil},
		{"org kpp changed", "org", map[string]string{"name": "ООО", "kpp": "7736-01-00"}, prevOrg, []string{"kpp"}},
		{"new card checks everything", "person", map[string]string{"name": "Иван", "passport": "45 10 12345"}, nil, []string{"passport"}},
		{"foreign flag switched off re-checks", "person", map[string]string{"name": "John", "passport": "AB 1234567"}, map[string]string{"name": "John", "passport": "AB 1234567", "passport_foreign": "true"}, []string{"passport"}},
		{"INN is always checked", "person", map[string]string{"name": "Иван", "inn": "123"}, map[string]string{"name": "Иван", "inn": "123"}, []string{"inn"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := partyReq{Kind: c.kind, Data: c.data}
			errs := validateParty(&req, c.prev)
			if len(errs) != len(c.errKeys) {
				t.Fatalf("errors %v, want keys %v", errs, c.errKeys)
			}
			for _, k := range c.errKeys {
				if errs[k] == "" {
					t.Fatalf("errors %v, want key %q", errs, k)
				}
			}
		})
	}
}

// parseRub (art. 395 calculator): 0.01 … 10 000 000 000.00 ₽, two decimals,
// spaces, no-break and narrow no-break spaces as group separators.
func TestParseRubBoundaries(t *testing.T) {
	cases := []struct {
		in   string
		kop  int64
		okay bool
	}{
		{"0,01", 1, true},
		{"1", 100, true},
		{"1,5", 150, true},
		{"1,001", 0, false},
		{"150 000,50", 15000050, true},
		{"150\u00a0000", 15000000, true},
		{"150\u202f000", 15000000, true},
		{"9999999999,99", 999999999999, true},
		{"10000000000", 1000000000000, true},
		{"10000000000,01", 0, false},
		{"99999999999999", 0, false},
		{"-1", 0, false},
		{"1e5", 0, false},
		{"١٢٣", 0, false},
		{"", 0, false},
		// A tab is not a group separator, here and in the browser (lib/money.ts).
		{"1\t000", 0, false},
	}
	for _, c := range cases {
		k, ok := parseRub(c.in)
		if ok != c.okay || (ok && k != c.kop) {
			t.Errorf("parseRub(%q) = %d, %v; want %d, %v", c.in, k, ok, c.kop, c.okay)
		}
	}
	// "0" parses (0 kopecks) but the calculator refuses a zero debt.
	if k, ok := parseRub("0"); !ok || k != 0 {
		t.Errorf("parseRub(0) = %d, %v", k, ok)
	}
}

// Sign-up through HTTP: password 7/8/128/129 runes, name 100/101 runes.
func TestRegisterBoundariesHTTP(t *testing.T) {
	ts, _ := newTestServer(t)
	cases := []struct {
		name     string
		password string
		userName string
		want     int
		field    string
	}{
		{"password 7 runes", strings.Repeat("ж", 7), "", 422, "password"},
		{"password 8 runes", strings.Repeat("ж", 8), "", 202, ""},
		{"password 128 emoji", strings.Repeat("🔐", 128), "", 202, ""},
		{"password 129 runes", strings.Repeat("a", 129), "", 422, "password"},
		{"name 100 runes", testPassword, strings.Repeat("Я", 100), 202, ""},
		{"name 101 runes", testPassword, strings.Repeat("Я", 101), 422, "name"},
		{"name with html", testPassword, "<script>alert(1)</script>", 202, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cl := newClient(t, ts)
			r := cl.do("POST", "/auth/register", map[string]any{"email": uniqueEmail(), "password": c.password, "name": c.userName, "consent": true})
			if r.Code != c.want {
				t.Fatalf("status %d, want %d: %s", r.Code, c.want, r.Body)
			}
			if c.field != "" {
				var body struct {
					Fields map[string]string `json:"fields"`
				}
				r.JSON(t, &body)
				if body.Fields[c.field] == "" {
					t.Fatalf("no error for %q: %s", c.field, r.Body)
				}
			}
		})
	}
	// The name comes back as plain text, exactly as typed.
	cl := newClient(t, ts)
	const name = "<b>Анна</b> 👩‍⚖️"
	email := uniqueEmail()
	cl.do("POST", "/auth/register", map[string]any{"email": email, "password": testPassword, "name": name, "consent": true})
	cl.do("POST", "/auth/login", map[string]any{"email": email, "password": testPassword})
	r := cl.do("GET", "/auth/me", nil)
	var got struct {
		User struct {
			Name string `json:"name"`
		} `json:"user"`
	}
	r.JSON(t, &got)
	if r.Code != 200 || got.User.Name != name || strings.Contains(r.Body, "<b>") {
		t.Fatalf("name must come back as the same text, HTML-escaped in JSON: %d %s", r.Code, r.Body)
	}
}

// Login: the wrong password and an unknown email give the same answer.
func TestLoginNegativeHTTP(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	email := c.register()
	cases := []struct{ email, password string }{
		{email, "wrong-password"},
		{email, testPassword + " "}, // a trailing space is part of the password
		{email, strings.ToUpper(testPassword)},
		{"nobody-" + email, testPassword},
		{email, strings.Repeat("a", 10000)}, // very long: still just «wrong»
	}
	for _, cs := range cases {
		r := newClient(t, ts).do("POST", "/auth/login", map[string]string{"email": cs.email, "password": cs.password})
		if r.Code != 401 || !strings.Contains(r.Body, "Неверная почта или пароль") {
			t.Errorf("login(%d-char password): %d %s", len(cs.password), r.Code, r.Body)
		}
	}
	// The email is matched case-insensitively.
	if r := newClient(t, ts).do("POST", "/auth/login", map[string]string{"email": strings.ToUpper(email), "password": testPassword}); r.Code != 200 {
		t.Errorf("login with an upper-case email: %d %s", r.Code, r.Body)
	}
}
