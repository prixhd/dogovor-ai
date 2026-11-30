package main

import (
	"net/http"
	"testing"
)

// A whole-request read or write timeout would cancel long AI requests
// (chat streams, contract checks, drafting) in the middle.
func TestServerHasNoRequestTimeouts(t *testing.T) {
	s := newHTTPServer(":0", http.NotFoundHandler())
	if s.ReadTimeout != 0 || s.WriteTimeout != 0 {
		t.Fatalf("ReadTimeout=%v WriteTimeout=%v: long AI requests would be cut", s.ReadTimeout, s.WriteTimeout)
	}
	if s.ReadHeaderTimeout == 0 || s.IdleTimeout == 0 {
		t.Fatal("slow headers and idle connections must still be limited")
	}
}
