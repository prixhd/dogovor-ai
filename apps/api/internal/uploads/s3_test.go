package uploads

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"
)

// fakeS3 runs an in-process S3 server (same protocol as a real one) with one
// bucket and returns a store on it and the backend to inspect.
func fakeS3(t *testing.T) (*S3, *s3mem.Backend) {
	t.Helper()
	backend := s3mem.New()
	if err := backend.CreateBucket("pictures"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(gofakes3.New(backend).Server())
	t.Cleanup(srv.Close)
	s, err := NewS3(context.Background(), S3Config{Endpoint: strings.TrimPrefix(srv.URL, "http://"), Bucket: "pictures",
		AccessKey: "test", SecretKey: "test-secret", Insecure: true})
	if err != nil {
		t.Fatal(err)
	}
	return s, backend
}

func TestS3SaveOpen(t *testing.T) {
	ctx := context.Background()
	s, _ := fakeS3(t)
	name, err := s.Save(ctx, png)
	if err != nil || !strings.HasSuffix(name, ".png") || strings.ContainsAny(name, "/\\") {
		t.Fatalf("save: %q %v", name, err)
	}
	f, ct, err := s.Open(ctx, name)
	if err != nil || ct != "image/png" {
		t.Fatalf("open: %v %s", err, ct)
	}
	defer func() { _ = f.Close() }()
	b, _ := io.ReadAll(f)
	if !bytes.Equal(b, png) {
		t.Fatal("content differs")
	}
	// Range requests seek inside the object.
	if _, err := f.Seek(4, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	rest, _ := io.ReadAll(f)
	if !bytes.Equal(rest, png[4:]) {
		t.Fatal("seek: content differs")
	}
}

// Checks run before anything reaches the bucket.
func TestS3RejectsBeforeUpload(t *testing.T) {
	ctx := context.Background()
	s, backend := fakeS3(t)
	if _, err := s.Save(ctx, []byte("just text")); !errors.Is(err, ErrType) {
		t.Fatalf("text: %v", err)
	}
	if _, err := s.Save(ctx, append(append([]byte{}, png...), make([]byte, MaxSize)...)); !errors.Is(err, ErrTooBig) {
		t.Fatalf("big: %v", err)
	}
	list, err := backend.ListBucket("pictures", nil, gofakes3.ListBucketPage{})
	if err != nil || len(list.Contents) != 0 {
		t.Fatalf("bucket after rejected uploads: %d objects, %v", len(list.Contents), err)
	}
	for _, bad := range []string{"../etc/passwd", "a/b.png", "x.svg", ""} {
		if _, _, err := s.Open(ctx, bad); !errors.Is(err, ErrName) {
			t.Errorf("open %q: %v", bad, err)
		}
	}
}

// A missing picture is "not found" in both stores, so the handler can tell it
// from a storage failure.
func TestMissingIsNotFound(t *testing.T) {
	ctx := context.Background()
	s, _ := fakeS3(t)
	const name = "0123456789abcdef0123456789abcdef.png"
	if _, _, err := s.Open(ctx, name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("s3: %v", err)
	}
	if _, _, err := (Local{Dir: t.TempDir()}).Open(ctx, name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("local: %v", err)
	}
}

// A wrong bucket name stops the API at start instead of losing uploads.
func TestNewS3NeedsTheBucket(t *testing.T) {
	srv := httptest.NewServer(gofakes3.New(s3mem.New()).Server())
	t.Cleanup(srv.Close)
	_, err := NewS3(context.Background(), S3Config{Endpoint: strings.TrimPrefix(srv.URL, "http://"), Bucket: "missing",
		AccessKey: "test", SecretKey: "test-secret", Insecure: true})
	if err == nil {
		t.Fatal("missing bucket accepted")
	}
}

// A storage that stops answering must fail fast (503), not hold the picture
// request for minutes on the client's default waits and ten retries.
func TestS3HungStorageFailsFast(t *testing.T) {
	old := s3ResponseTimeout
	s3ResponseTimeout = 200 * time.Millisecond
	t.Cleanup(func() { s3ResponseTimeout = old })

	backend := s3mem.New()
	if err := backend.CreateBucket("pictures"); err != nil {
		t.Fatal(err)
	}
	var hang atomic.Bool
	release := make(chan struct{})
	fake := gofakes3.New(backend).Server()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hang.Load() {
			select {
			case <-release:
			case <-r.Context().Done():
			}
			return
		}
		fake.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	s, err := NewS3(context.Background(), S3Config{Endpoint: strings.TrimPrefix(srv.URL, "http://"), Bucket: "pictures",
		AccessKey: "test", SecretKey: "test-secret", Insecure: true})
	if err != nil {
		t.Fatal(err)
	}
	hang.Store(true)

	done := make(chan error, 1)
	start := time.Now()
	go func() {
		_, _, err := s.Open(context.Background(), "0123456789abcdef0123456789abcdef.png")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || errors.Is(err, ErrNotFound) {
			t.Fatalf("hung storage: %v, want a storage error", err)
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Fatalf("took %v", d)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("open still waiting on a hung storage after 8s")
	}
}

// A bucket removed while the API runs is a storage failure (503 and a log
// line), not "every picture is missing" (silent 404s): S3 answers a HEAD for
// a key in a missing bucket with the same bodiless 404 as a missing key.
func TestS3MissingBucketIsNotNotFound(t *testing.T) {
	s, backend := fakeS3(t)
	if err := backend.DeleteBucket("pictures"); err != nil {
		t.Fatal(err)
	}
	_, _, err := s.Open(context.Background(), "0123456789abcdef0123456789abcdef.png")
	if err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("missing bucket: %v, want a storage error", err)
	}
}
