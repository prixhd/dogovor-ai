package uploads

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// S3Config points at an S3-compatible bucket (Yandex Object Storage,
// Selectel, VK Cloud, MinIO). Insecure (no TLS) is for a local stand only.
type S3Config struct {
	Endpoint, Bucket, AccessKey, SecretKey, Region string
	Insecure                                       bool
}

// S3 stores files in a private bucket; the API serves them, so the keys and
// the bucket address never reach the browser.
type S3 struct {
	c      *minio.Client
	bucket string
	// bucketSeenUntil caches (unix nanos) a recent "the bucket exists", so a
	// missing picture costs one request, not two.
	bucketSeenUntil atomic.Int64
}

const (
	s3MaxRetries  = 3
	s3DialTimeout = 5 * time.Second
	bucketSeenFor = time.Minute
)

// NewS3 connects and checks that the bucket exists, so a wrong name or key
// stops the API at start instead of failing every upload.
func NewS3(ctx context.Context, c S3Config) (*S3, error) {
	if c.Endpoint == "" || c.Bucket == "" || c.AccessKey == "" || c.SecretKey == "" {
		return nil, errors.New("S3_ENDPOINT, S3_BUCKET, S3_ACCESS_KEY and S3_SECRET_KEY are required")
	}
	// The client's own defaults (30 s to connect, a minute per answer, ten
	// retries) would hold a picture request for minutes when the storage
	// hangs; bound each step instead. The body itself is not time-limited, so
	// a slow reader still gets the whole picture.
	tr, err := minio.DefaultTransport(!c.Insecure)
	if err != nil {
		return nil, err
	}
	tr.DialContext = (&net.Dialer{Timeout: s3DialTimeout, KeepAlive: 30 * time.Second}).DialContext
	tr.ResponseHeaderTimeout = s3ResponseTimeout
	cl, err := minio.New(c.Endpoint, &minio.Options{
		Creds:      credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""),
		Secure:     !c.Insecure,
		Region:     c.Region,
		Transport:  tr,
		MaxRetries: s3MaxRetries,
	})
	if err != nil {
		return nil, err
	}
	ok, err := cl.BucketExists(ctx, c.Bucket)
	if err != nil {
		return nil, fmt.Errorf("S3 bucket %q: %w", c.Bucket, err)
	}
	if !ok {
		return nil, fmt.Errorf("S3 bucket %q does not exist", c.Bucket)
	}
	return &S3{c: cl, bucket: c.Bucket}, nil
}

// Save checks an image and puts it under a random name.
func (s *S3) Save(ctx context.Context, data []byte) (string, error) {
	name, ctype, err := prepare(data)
	if err != nil {
		return "", err
	}
	_, err = s.c.PutObject(ctx, s.bucket, name, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{ContentType: ctype})
	if err != nil {
		return "", err
	}
	return name, nil
}

// Open returns a stored object (seekable, for range requests) and its
// content type; only server-made names.
func (s *S3) Open(ctx context.Context, name string) (io.ReadSeekCloser, string, error) {
	if !nameRe.MatchString(name) {
		return nil, "", ErrName
	}
	obj, err := s.c.GetObject(ctx, s.bucket, name, minio.GetObjectOptions{})
	if err != nil {
		return nil, "", err
	}
	// GetObject is lazy: Stat asks the bucket and tells "missing" apart.
	info, err := obj.Stat()
	if err != nil {
		_ = obj.Close()
		if minio.ToErrorResponse(err).Code == minio.NoSuchKey {
			return nil, "", s.missing(ctx)
		}
		return nil, "", err
	}
	return s3File{obj, info.ETag}, ctypes[filepath.Ext(name)], nil
}

// s3File is a stored object with the ETag its HEAD answer carried: a
// browser revalidating a picture gets 304 without the object being read.
type s3File struct {
	*minio.Object
	etag string
}

func (f s3File) ETag() string { return f.etag }

// s3ResponseTimeout bounds the wait for each answer from the storage.
var s3ResponseTimeout = 10 * time.Second

// missing tells a missing key from a missing bucket: S3 answers a HEAD for
// either with the same bodiless 404, and a bucket removed at runtime must
// show as a storage failure, not as every picture quietly gone.
func (s *S3) missing(ctx context.Context) error {
	if time.Now().UnixNano() < s.bucketSeenUntil.Load() {
		return ErrNotFound
	}
	ok, err := s.c.BucketExists(ctx, s.bucket)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("S3 bucket %q does not exist", s.bucket)
	}
	s.bucketSeenUntil.Store(time.Now().Add(bucketSeenFor).UnixNano())
	return ErrNotFound
}
