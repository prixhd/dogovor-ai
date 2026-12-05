package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"

	"github.com/dogovor-ai/api/internal/config"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/uploads"
)

// fakeS3Config starts an in-process S3 server with one bucket.
func fakeS3Config(t *testing.T) config.Config {
	t.Helper()
	backend := s3mem.New()
	if err := backend.CreateBucket("pictures"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(gofakes3.New(backend).Server())
	t.Cleanup(srv.Close)
	return config.Config{S3Endpoint: strings.TrimPrefix(srv.URL, "http://"), S3Bucket: "pictures", S3AccessKey: "test", S3SecretKey: "test-secret", S3Insecure: true}
}

func TestUploadStorageFromConfig(t *testing.T) {
	ctx := context.Background()
	st, err := uploadStorage(ctx, config.Config{UploadsDir: t.TempDir()})
	if _, ok := st.(uploads.Local); err != nil || !ok {
		t.Fatalf("no S3 settings: %T %v", st, err)
	}
	st, err = uploadStorage(ctx, fakeS3Config(t))
	if _, ok := st.(*uploads.S3); err != nil || !ok {
		t.Fatalf("S3 settings: %T %v", st, err)
	}
	half := fakeS3Config(t)
	half.S3SecretKey = ""
	if _, err := uploadStorage(ctx, half); err == nil {
		t.Fatal("S3 without a secret key accepted")
	}
}

// An editor uploads through the admin and the picture is served from the
// bucket at the usual address, with the usual headers.
func TestUploadsThroughS3(t *testing.T) {
	cfg := fakeS3Config(t)
	st, err := uploadStorage(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	ts, s := newTestServer(t, func(s *Server) { s.Uploads = st })
	ed := newClient(t, ts)
	asRole(t, s, ed, store.RoleEditor)
	up := ed.uploadImage("cover.png", pngBytes)
	var u struct{ URL string }
	_ = json.Unmarshal([]byte(up.Body), &u)
	if up.Code != 201 || !strings.HasPrefix(u.URL, "/api/uploads/") {
		t.Fatalf("upload: %d %s", up.Code, up.Body)
	}
	served := ed.do("GET", strings.TrimPrefix(u.URL, "/api"), nil)
	if served.Code != 200 || !strings.HasPrefix(served.Body, "\x89PNG") || strings.Contains(served.Body, "GPS") {
		t.Fatalf("served: %d", served.Code)
	}
	if served.Header.Get("Content-Type") != "image/png" || !strings.Contains(served.Header.Get("Cache-Control"), "immutable") ||
		!strings.Contains(served.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("headers: %v", served.Header)
	}
	// A browser that has the picture asks with its ETag and gets 304: the
	// bucket is asked once (HEAD), the picture itself is not downloaded.
	etag := served.Header.Get("ETag")
	if etag == "" {
		t.Fatal("no ETag on a picture from the bucket")
	}
	req, _ := http.NewRequest("GET", ts.URL+strings.TrimPrefix(u.URL, "/api"), nil)
	req.Header.Set("If-None-Match", etag)
	again, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = again.Body.Close()
	if again.StatusCode != http.StatusNotModified {
		t.Fatalf("conditional request: %d, want 304", again.StatusCode)
	}
}

// brokenStorage stands for an unreachable bucket.
type brokenStorage struct{}

func (brokenStorage) Save(context.Context, []byte) (string, error) {
	return "", errors.New("connection refused")
}
func (brokenStorage) Open(context.Context, string) (io.ReadSeekCloser, string, error) {
	return nil, "", errors.New("connection refused")
}

// A storage failure is "try later", not "no such picture".
func TestUploadStorageFailureIs503(t *testing.T) {
	ts, _ := newTestServer(t, func(s *Server) { s.Uploads = brokenStorage{} })
	c := newClient(t, ts)
	if r := c.do("GET", "/uploads/0123456789abcdef0123456789abcdef.png", nil); r.Code != 503 {
		t.Fatalf("broken storage: %d", r.Code)
	}
	ts2, _ := newTestServer(t, func(s *Server) { s.Cfg.UploadsDir = t.TempDir() })
	if r := newClient(t, ts2).do("GET", "/uploads/0123456789abcdef0123456789abcdef.png", nil); r.Code != 404 {
		t.Fatalf("missing picture: %d", r.Code)
	}
}

// An unreachable bucket is logged once a minute, not on every request.
func TestBrokenStorageLoggedOncePerMinute(t *testing.T) {
	var buf bytes.Buffer
	ts, _ := newTestServer(t, func(s *Server) {
		s.Uploads = brokenStorage{}
		s.Log = slog.New(slog.NewTextHandler(&buf, nil))
	})
	c := newClient(t, ts)
	for range 3 {
		if r := c.do("GET", "/uploads/0123456789abcdef0123456789abcdef.png", nil); r.Code != 503 {
			t.Fatalf("%d", r.Code)
		}
	}
	if n := strings.Count(buf.String(), "uploads: open"); n != 1 {
		t.Fatalf("logged %d times:\n%s", n, buf.String())
	}
}
