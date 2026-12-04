package uploads

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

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
