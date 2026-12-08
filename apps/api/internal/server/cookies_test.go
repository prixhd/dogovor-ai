package server

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// setCookie finds a (non-deleting) Set-Cookie of the response by its name.
func setCookie(h http.Header, name string) *http.Cookie {
	res := http.Response{Header: h}
	for _, c := range res.Cookies() {
		if c.Name == name && c.MaxAge >= 0 {
			return c
		}
	}
	return nil
}

// meWith calls /auth/me with a raw Cookie header (the test client's jar
// would not send Secure cookies over plain HTTP) and reports whether the
// request was authenticated.
func meWith(t *testing.T, base, cookie string) bool {
	t.Helper()
	req, _ := http.NewRequest("GET", base+"/auth/me", nil)
	req.Header.Set("Cookie", cookie)
	req.Header.Set("X-Forwarded-For", "10.9.9.9")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	return res.StatusCode == 200 && !strings.Contains(string(b), `"user":null`)
}

// signUp registers and signs in, returning the login response.
func signUp(t *testing.T, c *client) resp {
	t.Helper()
	email := uniqueEmail()
	if r := c.do("POST", "/auth/register", map[string]any{"email": email, "password": testPassword, "name": "Тест", "consent": true}); r.Code != http.StatusAccepted {
		t.Fatalf("register: %d %s", r.Code, r.Body)
	}
	r := c.do("POST", "/auth/login", map[string]any{"email": email, "password": testPassword})
	if r.Code != 200 {
		t.Fatalf("login: %d %s", r.Code, r.Body)
	}
	return r
}

func TestSecureCookiesUseHostPrefix(t *testing.T) {
	ts, _ := newTestServer(t, func(s *Server) { s.Cfg.CookieSecure = true })
	c := newClient(t, ts)
	r := signUp(t, c)
	sid := setCookie(r.Header, "__Host-sid")
	csrf := setCookie(r.Header, "__Host-csrf_token")
	if sid == nil || csrf == nil {
		t.Fatalf("expected __Host- cookies, got %v", r.Header.Values("Set-Cookie"))
	}
	for _, ck := range []*http.Cookie{sid, csrf} {
		if !ck.Secure || ck.Path != "/" || ck.Domain != "" {
			t.Fatalf("%s must be Secure, Path=/, no Domain: %+v", ck.Name, ck)
		}
	}
	if setCookie(r.Header, "sid") != nil || setCookie(r.Header, "csrf_token") != nil {
		t.Fatal("unprefixed cookies must not be set")
	}
	if !meWith(t, ts.URL, "__Host-sid="+sid.Value) {
		t.Fatal("prefixed session must authenticate")
	}
	if meWith(t, ts.URL, "sid="+sid.Value) {
		t.Fatal("plain sid must not authenticate when cookies are Secure")
	}

	// Logout deletes the new names and the old unprefixed ones.
	req, _ := http.NewRequest("POST", ts.URL+"/auth/logout", nil)
	req.Header.Set("Cookie", "__Host-sid="+sid.Value+"; __Host-csrf_token="+csrf.Value)
	req.Header.Set("X-CSRF-Token", csrf.Value)
	req.Header.Set("X-Forwarded-For", "10.9.9.9")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	lines := res.Header.Values("Set-Cookie")
	for _, want := range []string{"__Host-sid", "__Host-csrf_token", "sid", "csrf_token"} {
		found := false
		for _, l := range lines {
			if strings.HasPrefix(l, want+"=") {
				found = true
				if !strings.Contains(l, "Secure") || !strings.Contains(l, "Path=/") {
					t.Fatalf("deletion must carry Secure and Path=/: %s", l)
				}
			}
		}
		if !found {
			t.Fatalf("logout must delete %s, got %v", want, lines)
		}
	}
}

func TestPlainCookieNamesWithoutSecure(t *testing.T) {
	ts, _ := newTestServer(t)
	r := signUp(t, newClient(t, ts))
	if setCookie(r.Header, "sid") == nil || setCookie(r.Header, "csrf_token") == nil {
		t.Fatalf("expected plain names, got %v", r.Header.Values("Set-Cookie"))
	}
	if strings.Contains(strings.Join(r.Header.Values("Set-Cookie"), ";"), "__Host-") {
		t.Fatal("no prefix without Secure")
	}
}
