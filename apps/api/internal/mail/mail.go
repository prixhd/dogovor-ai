// Package mail sends plain-text transactional emails (address confirmation,
// password reset) over SMTP.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"sync"
	"time"
)

// Message is one email. Text is the plain-text body.
type Message struct{ To, Subject, Text string }

// Mailer sends messages.
type Mailer interface {
	Send(ctx context.Context, m Message) error
}

// Config describes an SMTP relay. TLS: "starttls" (port 587), "tls"
// (implicit, port 465) or "none" (local Mailpit only).
type Config struct {
	Host, Port, User, Password, From, TLS string
}

// SMTP sends through an SMTP relay.
type SMTP struct{ c Config }

// NewSMTP checks the configuration.
func NewSMTP(c Config) (*SMTP, error) {
	if c.Host == "" || c.Port == "" {
		return nil, errors.New("SMTP_HOST and SMTP_PORT are required")
	}
	switch c.TLS {
	case "":
		c.TLS = "starttls"
	case "starttls", "tls", "none":
	default:
		return nil, errors.New("SMTP_TLS must be starttls, tls or none")
	}
	if _, err := mail.ParseAddress(c.From); err != nil {
		return nil, fmt.Errorf("SMTP_FROM is not an address: %w", err)
	}
	return &SMTP{c}, nil
}

// Send delivers a message; the context bounds the whole SMTP dialogue.
func (m *SMTP) Send(ctx context.Context, msg Message) error {
	raw, err := build(m.c.From, msg, time.Now())
	if err != nil {
		return err
	}
	from, _ := mail.ParseAddress(m.c.From)
	addr := net.JoinHostPort(m.c.Host, m.c.Port)
	d := net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	if m.c.TLS == "tls" {
		conn, err = (&tls.Dialer{NetDialer: &d, Config: &tls.Config{ServerName: m.c.Host, MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	}
	c, err := smtp.NewClient(conn, m.c.Host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer func() { _ = c.Close() }()
	if m.c.TLS == "starttls" {
		if err := c.StartTLS(&tls.Config{ServerName: m.c.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if m.c.User != "" {
		if err := c.Auth(smtp.PlainAuth("", m.c.User, m.c.Password, m.c.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(msg.To); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(raw); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// build renders the message. It refuses line breaks in headers and anything
// but a single plain address as the recipient (no header injection).
func build(from string, msg Message, now time.Time) ([]byte, error) {
	if strings.ContainsAny(msg.To+msg.Subject, "\r\n") {
		return nil, errors.New("mail: line break in a header")
	}
	to, err := mail.ParseAddress(msg.To)
	if err != nil || to.Address != msg.To {
		return nil, errors.New("mail: recipient must be a plain address")
	}
	fromAddr, err := mail.ParseAddress(from)
	if err != nil {
		return nil, err
	}
	id := make([]byte, 12)
	_, _ = rand.Read(id)
	domain := fromAddr.Address[strings.LastIndex(fromAddr.Address, "@")+1:]
	var b bytes.Buffer
	h := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	h("From", fromAddr.String())
	h("To", to.Address)
	h("Subject", mime.QEncoding.Encode("utf-8", msg.Subject))
	h("Date", now.Format(time.RFC1123Z))
	h("Message-ID", "<"+hex.EncodeToString(id)+"@"+domain+">")
	h("Auto-Submitted", "auto-generated")
	h("MIME-Version", "1.0")
	h("Content-Type", "text/plain; charset=utf-8")
	h("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	qp := quotedprintable.NewWriter(&b)
	if _, err := qp.Write([]byte(strings.ReplaceAll(msg.Text, "\n", "\r\n"))); err != nil {
		return nil, err
	}
	if err := qp.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Memory keeps messages instead of sending them (tests).
type Memory struct {
	mu   sync.Mutex
	Sent []Message
}

// Send records the message.
func (m *Memory) Send(_ context.Context, msg Message) error {
	if _, err := build("test@dogovor.test", msg, time.Now()); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Sent = append(m.Sent, msg)
	return nil
}

// All returns the messages to an address, oldest first.
func (m *Memory) All(to string) []Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Message
	for _, msg := range m.Sent {
		if msg.To == to {
			out = append(out, msg)
		}
	}
	return out
}

// Last returns the latest message to an address.
func (m *Memory) Last(to string) (Message, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.Sent) - 1; i >= 0; i-- {
		if m.Sent[i].To == to {
			return m.Sent[i], true
		}
	}
	return Message{}, false
}
