package main

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

// A whole-request read or write timeout would cancel long AI requests
// (chat streams, contract checks, drafting) in the middle.
func TestServerHasNoRequestTimeouts(t *testing.T) {
	s := newHTTPServer(":0", http.NotFoundHandler(), context.Background())
	if s.ReadTimeout != 0 || s.WriteTimeout != 0 {
		t.Fatalf("ReadTimeout=%v WriteTimeout=%v: long AI requests would be cut", s.ReadTimeout, s.WriteTimeout)
	}
	if s.ReadHeaderTimeout == 0 || s.IdleTimeout == 0 {
		t.Fatal("slow headers and idle connections must still be limited")
	}
}

// At a deploy a long request (an AI answer) is cut before the shutdown
// deadline, so its handler answers while the database pool is still open:
// the request context is cancelled cutAfter the signal, Shutdown waits up
// to total.
func TestShutdownCutsLongRequestsBeforeTheDeadline(t *testing.T) {
	base, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()
	started := make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	s := newHTTPServer("127.0.0.1:0", h, base)
	ln, err := net.Listen("tcp", s.Addr)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = s.Serve(ln) }()
	got := make(chan int, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String())
		if err != nil {
			got <- 0
			return
		}
		_ = resp.Body.Close()
		got <- resp.StatusCode
	}()
	<-started
	stopped := false
	begin := time.Now()
	shutdown(s, func() { stopped = true }, cancelBase, 50*time.Millisecond, 2*time.Second)
	if !stopped {
		t.Fatal("the server was not marked stopping")
	}
	if code := <-got; code != http.StatusServiceUnavailable {
		t.Fatalf("the long request got %d, want its handler's 503", code)
	}
	if d := time.Since(begin); d > time.Second {
		t.Fatalf("shutdown took %v: the request was not cut", d)
	}
}
