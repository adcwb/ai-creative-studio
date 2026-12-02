package blob

import (
	"context"
	"errors"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
)

// LocalStore stores streaming asset blobs safely under a bounded directory.
type LocalStore struct {
	baseDir string
}

func NewLocalStore(baseDir string) (*LocalStore, error) {
	abs, err := filepath.Abs(strings.TrimSpace(baseDir))
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return nil, err
	}
	return &LocalStore{baseDir: abs}, nil
}

func (l *LocalStore) resolveKey(key string) (string, error) {
	clean := filepath.Clean(strings.TrimSpace(strings.TrimLeft(key, `/\`)))
	if clean == "" || clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(key) {
		return "", errors.New("invalid blob object key")
	}
	joined := filepath.Join(l.baseDir, clean)
	rel, err := filepath.Rel(l.baseDir, joined)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", errors.New("blob path escapes base directory")
	}
	return joined, nil
}

func (l *LocalStore) PutStream(_ context.Context, key string, r io.Reader, contentType string) (ObjectInfo, error) {
	target, err := l.resolveKey(key)
	if err != nil {
		return ObjectInfo{}, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return ObjectInfo{}, err
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return ObjectInfo{}, err
	}
	defer f.Close()
	n, err := io.Copy(f, r)
	if err != nil {
		return ObjectInfo{}, err
	}
	return ObjectInfo{Key: key, ContentType: contentType, SizeBytes: n}, nil
}

func (l *LocalStore) GetStream(_ context.Context, key string) (io.ReadCloser, error) {
	target, err := l.resolveKey(key)
	if err != nil {
		return nil, err
	}
	return os.Open(target)
}

func (l *LocalStore) Stat(_ context.Context, key string) (ObjectInfo, error) {
	target, err := l.resolveKey(key)
	if err != nil {
		return ObjectInfo{}, err
	}
	st, err := os.Stat(target)
	if err != nil {
		return ObjectInfo{}, err
	}
	ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(target)))
	if ct == "" {
		ct = "application/octet-stream"
	}
	return ObjectInfo{
		Key:         key,
		ContentType: ct,
		SizeBytes:   st.Size(),
	}, nil
}

type fileRangeReadCloser struct {
	*io.LimitedReader
	f *os.File
}

func (r *fileRangeReadCloser) Close() error {
	return r.f.Close()
}

func (l *LocalStore) GetRange(_ context.Context, key string, start, end int64) (io.ReadCloser, ObjectInfo, error) {
	if start < 0 || (end >= 0 && end < start) {
		return nil, ObjectInfo{}, ErrInvalidRange
	}
	target, err := l.resolveKey(key)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	f, err := os.Open(target)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, ObjectInfo{}, err
	}
	total := st.Size()
	if total == 0 || start >= total {
		_ = f.Close()
		return nil, ObjectInfo{}, ErrInvalidRange
	}
	if end < 0 || end >= total {
		end = total - 1
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, ObjectInfo{}, err
	}
	ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(target)))
	if ct == "" {
		ct = "application/octet-stream"
	}
	length := end - start + 1
	return &fileRangeReadCloser{
		LimitedReader: &io.LimitedReader{R: f, N: length},
		f:             f,
	}, ObjectInfo{Key: key, ContentType: ct, SizeBytes: total}, nil
}

func (l *LocalStore) Delete(_ context.Context, key string) error {
	target, err := l.resolveKey(key)
	if err != nil {
		return err
	}
	return os.Remove(target)
}
