package uploads

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"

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
}

// NewS3 connects and checks that the bucket exists, so a wrong name or key
// stops the API at start instead of failing every upload.
func NewS3(ctx context.Context, c S3Config) (*S3, error) {
	if c.Endpoint == "" || c.Bucket == "" || c.AccessKey == "" || c.SecretKey == "" {
		return nil, errors.New("S3_ENDPOINT, S3_BUCKET, S3_ACCESS_KEY and S3_SECRET_KEY are required")
	}
	cl, err := minio.New(c.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""),
		Secure: !c.Insecure,
		Region: c.Region,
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
	if _, err := obj.Stat(); err != nil {
		_ = obj.Close()
		if minio.ToErrorResponse(err).Code == minio.NoSuchKey {
			return nil, "", ErrNotFound
		}
		return nil, "", err
	}
	return obj, ctypes[filepath.Ext(name)], nil
}
