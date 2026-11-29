package mail

import (
	"bufio"
	"context"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"
)

func TestBuildMessage(t *testing.T) {
	raw, err := build("договор.ai <no-reply@dogovor.test>", Message{To: "anna@example.ru", Subject: "Подтвердите почту", Text: "Ссылка: https://dogovor.test/verify?token=abc\nДействует 24 часа."}, time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	dec := new(mime.WordDecoder)
	subj, _ := dec.DecodeHeader(m.Header.Get("Subject"))
	if subj != "Подтвердите почту" || m.Header.Get("To") != "anna@example.ru" {
		t.Fatalf("headers: %q %q", subj, m.Header.Get("To"))
	}
	if !strings.Contains(m.Header.Get("Content-Type"), "charset=utf-8") || m.Header.Get("Message-Id") == "" || m.Header.Get("Date") == "" {
		t.Fatalf("headers: %v", m.Header)
	}
	body, _ := io.ReadAll(m.Body)
	if !strings.Contains(decodeQP(t, string(body)), "verify?token=abc") {
		t.Fatalf("body: %s", body)
	}
}

func TestBuildRejectsHeaderInjection(t *testing.T) {
	for _, msg := range []Message{
		{To: "a@b.ru\r\nBcc: evil@x.ru", Subject: "x", Text: "y"},
		{To: "a@b.ru", Subject: "x\nBcc: evil@x.ru", Text: "y"},
		{To: "not an address", Subject: "x", Text: "y"},
	} {
		if _, err := build("no-reply@dogovor.test", msg, time.Now()); err == nil {
			t.Errorf("accepted %+v", msg)
		}
	}
}

// fakeSMTP speaks just enough SMTP and hands back the DATA it received.
func fakeSMTP(t *testing.T) (addr string, got chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	got = make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		r := bufio.NewReader(c)
		say := func(s string) { _, _ = io.WriteString(c, s+"\r\n") }
		say("220 fake")
		var data strings.Builder
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			cmd := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				say("250 fake")
			case strings.HasPrefix(cmd, "MAIL"), strings.HasPrefix(cmd, "RCPT"):
				say("250 ok")
			case cmd == "DATA":
				say("354 go")
				for {
					l, err := r.ReadString('\n')
					if err != nil || l == ".\r\n" {
						break
					}
					data.WriteString(l)
				}
				say("250 queued")
				got <- data.String()
			case cmd == "QUIT":
				say("221 bye")
				return
			default:
				say("502 no")
			}
		}
	}()
	return ln.Addr().String(), got
}

func TestSMTPSend(t *testing.T) {
	addr, got := fakeSMTP(t)
	host, port, _ := net.SplitHostPort(addr)
	m, err := NewSMTP(Config{Host: host, Port: port, From: "no-reply@dogovor.test", TLS: "none"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.Send(ctx, Message{To: "anna@example.ru", Subject: "Сброс пароля", Text: "Ссылка внутри"}); err != nil {
		t.Fatal(err)
	}
	select {
	case data := <-got:
		if !strings.Contains(data, "To: anna@example.ru") {
			t.Fatalf("data: %s", data)
		}
	case <-ctx.Done():
		t.Fatal("no DATA received")
	}
}

func TestNewSMTPValidates(t *testing.T) {
	for _, c := range []Config{{Host: "", Port: "25", From: "a@b.ru"}, {Host: "h", Port: "25", From: "a@b.ru", TLS: "maybe"}, {Host: "h", Port: "25", From: "bad"}} {
		if _, err := NewSMTP(c); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
}

func TestMemoryMailer(t *testing.T) {
	var m Memory
	_ = m.Send(context.Background(), Message{To: "a@b.ru", Subject: "s", Text: "t"})
	if last, ok := m.Last("a@b.ru"); !ok || last.Subject != "s" {
		t.Fatalf("memory: %+v %v", last, ok)
	}
}

func decodeQP(t *testing.T, s string) string {
	t.Helper()
	b, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(s)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
