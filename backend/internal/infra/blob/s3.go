package blob

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

const (
	maxS3PutBytes   = 64 << 20 // 64 MiB
	emptySHA256Hex  = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	defaultS3Region = "us-east-1"
)

// S3Store implements Store against any S3-compatible object storage (Silo, MinIO, AWS S3, Aliyun OSS, R2)
// using pure-stdlib AWS Signature Version 4 signing.
type S3Store struct {
	endpoint     *url.URL
	bucket       string
	region       string
	accessKey    string
	secretKey    string
	sessionToken string
	usePathStyle bool
	client       *http.Client
	now          func() time.Time
}

// NewS3Store validates S3Config and returns an AWS SigV4-capable Store.
func NewS3Store(cfg S3Config, client *http.Client) (*S3Store, error) {
	rawEndpoint := strings.TrimSpace(cfg.Endpoint)
	if rawEndpoint == "" {
		return nil, errors.New("BLOB_S3_ENDPOINT is required")
	}
	if !strings.Contains(rawEndpoint, "://") {
		scheme := "https"
		if !cfg.UseSSL {
			scheme = "http"
		}
		rawEndpoint = scheme + "://" + rawEndpoint
	}
	if err := netguard.ValidateOutboundEndpoint(rawEndpoint); err != nil {
		return nil, fmt.Errorf("invalid S3 endpoint: %w", err)
	}
	parsed, err := url.Parse(strings.TrimRight(rawEndpoint, "/"))
	if err != nil || parsed.Host == "" {
		return nil, errors.New("invalid S3 endpoint URL")
	}
	if parsed.Scheme == "http" && !cfg.AllowLoopbackHTTP && isLoopbackHost(parsed.Hostname()) {
		return nil, errors.New("loopback HTTP S3 endpoint requires BLOB_S3_ALLOW_LOOPBACK_HTTP=true")
	}

	bucket := strings.TrimSpace(cfg.Bucket)
	if bucket == "" || strings.ContainsAny(bucket, "/\\ ") {
		return nil, errors.New("valid BLOB_S3_BUCKET is required")
	}
	accessKey := strings.TrimSpace(cfg.AccessKey)
	secretKey := strings.TrimSpace(cfg.SecretKey)
	if accessKey == "" || secretKey == "" {
		return nil, errors.New("BLOB_S3_ACCESS_KEY and BLOB_S3_SECRET_KEY are required")
	}
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = defaultS3Region
	}
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}

	host := strings.ToLower(parsed.Hostname())
	usePathStyle := cfg.UsePathStyle || net.ParseIP(host) != nil || !strings.Contains(host, ".")

	return &S3Store{
		endpoint:     parsed,
		bucket:       bucket,
		region:       region,
		accessKey:    accessKey,
		secretKey:    secretKey,
		sessionToken: strings.TrimSpace(cfg.SessionToken),
		usePathStyle: usePathStyle,
		client:       client,
		now:          func() time.Time { return time.Now().UTC() },
	}, nil
}

// OpenFromEnv returns an S3Store when BLOB_S3_* settings are configured, otherwise falling back to LocalStore.
func OpenFromEnv(localFallbackDir string) (Store, string, error) {
	endpoint := strings.TrimSpace(os.Getenv("BLOB_S3_ENDPOINT"))
	bucket := strings.TrimSpace(os.Getenv("BLOB_S3_BUCKET"))
	accessKey := strings.TrimSpace(os.Getenv("BLOB_S3_ACCESS_KEY"))
	secretKey := strings.TrimSpace(os.Getenv("BLOB_S3_SECRET_KEY"))
	if endpoint != "" && bucket != "" && accessKey != "" && secretKey != "" {
		store, err := NewS3Store(S3Config{
			Endpoint:          endpoint,
			Bucket:            bucket,
			Region:            os.Getenv("BLOB_S3_REGION"),
			AccessKey:         accessKey,
			SecretKey:         secretKey,
			SessionToken:      os.Getenv("BLOB_S3_SESSION_TOKEN"),
			UseSSL:            strings.HasPrefix(strings.ToLower(endpoint), "https://"),
			UsePathStyle:      strings.EqualFold(strings.TrimSpace(os.Getenv("BLOB_S3_USE_PATH_STYLE")), "true"),
			AllowLoopbackHTTP: strings.EqualFold(strings.TrimSpace(os.Getenv("BLOB_S3_ALLOW_LOOPBACK_HTTP")), "true"),
		}, nil)
		if err != nil {
			return nil, "", err
		}
		return store, "s3", nil
	}
	local, err := NewLocalStore(localFallbackDir)
	if err != nil {
		return nil, "", err
	}
	return local, "local", nil
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func normalizeObjectKey(key string) (string, error) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" || strings.HasPrefix(trimmed, "/") || strings.Contains(trimmed, "\\") || strings.ContainsRune(trimmed, 0) {
		return "", errors.New("invalid blob object key")
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", errors.New("invalid blob object key")
	}
	return cleaned, nil
}

func escapeS3Key(cleanKey string) string {
	parts := strings.Split(cleanKey, "/")
	for i, part := range parts {
		parts[i] = awsPercentEncode(part)
	}
	return strings.Join(parts, "/")
}

func awsPercentEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteString(strings.ToUpper(hex.EncodeToString([]byte{c})))
		}
	}
	return b.String()
}

func (s *S3Store) objectURL(cleanKey string) *url.URL {
	escapedKey := escapeS3Key(cleanKey)
	basePath := strings.TrimRight(s.endpoint.Path, "/")
	u := *s.endpoint
	if s.usePathStyle {
		u.RawPath = basePath + "/" + awsPercentEncode(s.bucket) + "/" + escapedKey
		u.Path = basePath + "/" + s.bucket + "/" + cleanKey
		return &u
	}
	u.Host = s.bucket + "." + s.endpoint.Host
	u.RawPath = basePath + "/" + escapedKey
	u.Path = basePath + "/" + cleanKey
	return &u
}

func (s *S3Store) signRequest(req *http.Request, payloadHash string) {
	now := s.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	req.Header.Set("Host", req.URL.Host)
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	if s.sessionToken != "" {
		req.Header.Set("x-amz-security-token", s.sessionToken)
	}

	headersToSign := map[string]string{
		"host":                 req.URL.Host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	if s.sessionToken != "" {
		headersToSign["x-amz-security-token"] = s.sessionToken
	}
	if ct := strings.TrimSpace(req.Header.Get("Content-Type")); ct != "" {
		headersToSign["content-type"] = ct
	}

	headerNames := make([]string, 0, len(headersToSign))
	for k := range headersToSign {
		headerNames = append(headerNames, k)
	}
	sort.Strings(headerNames)

	var canonicalHeaders strings.Builder
	for _, k := range headerNames {
		canonicalHeaders.WriteString(k)
		canonicalHeaders.WriteByte(':')
		canonicalHeaders.WriteString(strings.Join(strings.Fields(headersToSign[k]), " "))
		canonicalHeaders.WriteByte('\n')
	}
	signedHeaders := strings.Join(headerNames, ";")

	canonicalURI := req.URL.EscapedPath()
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalURI,
		req.URL.RawQuery,
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	sum := sha256.Sum256([]byte(canonicalRequest))
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, s.region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(sum[:]),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+s.secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, s.region)
	kService := hmacSHA256(kRegion, "s3")
	kSigning := hmacSHA256(kService, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))

	authHeader := fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.accessKey, scope, signedHeaders, signature,
	)
	req.Header.Set("Authorization", authHeader)
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func (s *S3Store) PutStream(ctx context.Context, key string, r io.Reader, contentType string) (ObjectInfo, error) {
	cleanKey, err := normalizeObjectKey(key)
	if err != nil {
		return ObjectInfo{}, err
	}
	if r == nil {
		return ObjectInfo{}, errors.New("nil reader")
	}
	data, err := io.ReadAll(io.LimitReader(r, maxS3PutBytes+1))
	if err != nil {
		return ObjectInfo{}, err
	}
	if int64(len(data)) > maxS3PutBytes {
		return ObjectInfo{}, fmt.Errorf("object exceeds %d bytes", maxS3PutBytes)
	}
	ct := strings.TrimSpace(contentType)
	if ct == "" {
		ct = "application/octet-stream"
	}

	targetURL := s.objectURL(cleanKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL.String(), bytes.NewReader(data))
	if err != nil {
		return ObjectInfo{}, err
	}
	req.ContentLength = int64(len(data))
	req.Header.Set("Content-Type", ct)
	req.Header.Set("Content-Length", strconv.Itoa(len(data)))

	sum := sha256.Sum256(data)
	s.signRequest(req, hex.EncodeToString(sum[:]))

	resp, err := s.client.Do(req)
	if err != nil {
		return ObjectInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return ObjectInfo{}, fmt.Errorf("s3 PUT %s status %d: %s", cleanKey, resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	return ObjectInfo{
		Key:         cleanKey,
		ContentType: ct,
		SizeBytes:   int64(len(data)),
	}, nil
}

func (s *S3Store) GetStream(ctx context.Context, key string) (io.ReadCloser, error) {
	cleanKey, err := normalizeObjectKey(key)
	if err != nil {
		return nil, err
	}
	targetURL := s.objectURL(cleanKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL.String(), nil)
	if err != nil {
		return nil, err
	}
	s.signRequest(req, emptySHA256Hex)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotFound {
		_ = resp.Body.Close()
		return nil, os.ErrNotExist
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		_ = resp.Body.Close()
		return nil, fmt.Errorf("s3 GET %s status %d: %s", cleanKey, resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	return resp.Body, nil
}

func (s *S3Store) Stat(ctx context.Context, key string) (ObjectInfo, error) {
	cleanKey, err := normalizeObjectKey(key)
	if err != nil {
		return ObjectInfo{}, err
	}
	targetURL := s.objectURL(cleanKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, targetURL.String(), nil)
	if err != nil {
		return ObjectInfo{}, err
	}
	s.signRequest(req, emptySHA256Hex)

	resp, err := s.client.Do(req)
	if err != nil {
		return ObjectInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return ObjectInfo{}, os.ErrNotExist
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ObjectInfo{}, fmt.Errorf("s3 HEAD %s status %d", cleanKey, resp.StatusCode)
	}
	ct := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if ct == "" {
		ct = "application/octet-stream"
	}
	size := resp.ContentLength
	if size < 0 {
		if cl := strings.TrimSpace(resp.Header.Get("Content-Length")); cl != "" {
			if n, parseErr := strconv.ParseInt(cl, 10, 64); parseErr == nil {
				size = n
			}
		}
	}
	return ObjectInfo{
		Key:         cleanKey,
		ContentType: ct,
		SizeBytes:   size,
	}, nil
}

func (s *S3Store) GetRange(ctx context.Context, key string, start, end int64) (io.ReadCloser, ObjectInfo, error) {
	if start < 0 || (end >= 0 && end < start) {
		return nil, ObjectInfo{}, ErrInvalidRange
	}
	cleanKey, err := normalizeObjectKey(key)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	targetURL := s.objectURL(cleanKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL.String(), nil)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	rangeHeader := fmt.Sprintf("bytes=%d-", start)
	if end >= 0 {
		rangeHeader = fmt.Sprintf("bytes=%d-%d", start, end)
	}
	req.Header.Set("Range", rangeHeader)
	s.signRequest(req, emptySHA256Hex)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	if resp.StatusCode == http.StatusNotFound {
		_ = resp.Body.Close()
		return nil, ObjectInfo{}, os.ErrNotExist
	}
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		_ = resp.Body.Close()
		return nil, ObjectInfo{}, ErrInvalidRange
	}
	if resp.StatusCode != http.StatusPartialContent && (resp.StatusCode < 200 || resp.StatusCode >= 300) {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		_ = resp.Body.Close()
		return nil, ObjectInfo{}, fmt.Errorf("s3 GET range %s status %d: %s", cleanKey, resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	ct := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if ct == "" {
		ct = "application/octet-stream"
	}
	totalSize := resp.ContentLength
	if cr := strings.TrimSpace(resp.Header.Get("Content-Range")); cr != "" {
		if slash := strings.LastIndexByte(cr, '/'); slash >= 0 {
			if n, parseErr := strconv.ParseInt(strings.TrimSpace(cr[slash+1:]), 10, 64); parseErr == nil {
				totalSize = n
			}
		}
	}
	return resp.Body, ObjectInfo{
		Key:         cleanKey,
		ContentType: ct,
		SizeBytes:   totalSize,
	}, nil
}

func (s *S3Store) Delete(ctx context.Context, key string) error {
	cleanKey, err := normalizeObjectKey(key)
	if err != nil {
		return err
	}
	targetURL := s.objectURL(cleanKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, targetURL.String(), nil)
	if err != nil {
		return err
	}
	s.signRequest(req, emptySHA256Hex)

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("s3 DELETE %s status %d: %s", cleanKey, resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	return nil
}
