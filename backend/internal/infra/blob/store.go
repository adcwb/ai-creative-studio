package blob

import (
	"context"
	"errors"
	"io"
)

var ErrInvalidRange = errors.New("invalid byte range")

type ObjectInfo struct {
	Key         string
	ContentType string
	SizeBytes   int64
}

type S3Config struct {
	Endpoint          string
	Bucket            string
	Region            string
	AccessKey         string
	SecretKey         string
	SessionToken      string
	UseSSL            bool
	UsePathStyle      bool
	AllowLoopbackHTTP bool
}

// Store defines streaming object storage operations backed by S3/MinIO or local dev storage.
type Store interface {
	PutStream(ctx context.Context, key string, r io.Reader, contentType string) (ObjectInfo, error)
	GetStream(ctx context.Context, key string) (io.ReadCloser, error)
	Stat(ctx context.Context, key string) (ObjectInfo, error)
	GetRange(ctx context.Context, key string, start, end int64) (io.ReadCloser, ObjectInfo, error)
	Delete(ctx context.Context, key string) error
}
