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

// StatusError records a non-2xx S3 HTTP status and optional bounded XML S3 error code.
type StatusError struct {
	Op         string
	StatusCode int
	S3Code     string
}

func (e *StatusError) Error() string {
	if e.S3Code != "" {
		return fmt.Sprintf("s3 %s status %d (%s)", e.Op, e.StatusCode, e.S3Code)
	}
	return fmt.Sprintf("s3 %s status %d", e.Op, e.StatusCode)
}

func (e *StatusError) HTTPStatus() int { return e.StatusCode }

func parseS3ErrorCode(body []byte) string {
	raw := string(body)
	start := strings.Index(raw, "<Code>")
	if start < 0 {
		return ""
	}
	rest := raw[start+len("<Code>"):]
	end := strings.Index(rest, "</Code>")
	if end <= 0 || end > 64 {
		return ""
	}
	code := strings.TrimSpace(rest[:end])
	for _, r := range code {
		if !((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.') {
			return ""
		}
	}
	return code
}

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

func (s *S3Store) bucketURL() *url.URL {
	basePath := strings.TrimRight(s.endpoint.Path, "/")
	u := *s.endpoint
	if s.usePathStyle {
		u.RawPath = basePath + "/" + awsPercentEncode(s.bucket)
		u.Path = basePath + "/" + s.bucket
		return &u
	}
	u.Host = s.bucket + "." + s.endpoint.Host
	if basePath == "" {
		u.RawPath = "/"
		u.Path = "/"
	} else {
		u.RawPath = basePath
		u.Path = basePath
	}
	return &u
}

func canonicalHostForSign(u *url.URL) string {
	host := u.Host
	h, port, err := net.SplitHostPort(host)
	if err != nil {
		return host
	}
	if (u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443") {
		if strings.Contains(h, ":") {
			return "[" + h + "]"
		}
		return h
	}
	return host
}

func (s *S3Store) signRequest(req *http.Request, payloadHash string) {
	now := s.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	signHost := canonicalHostForSign(req.URL)
	req.Host = signHost
	req.Header.Set("Host", signHost)
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	if s.sessionToken != "" {
		req.Header.Set("x-amz-security-token", s.sessionToken)
	}

	headersToSign := map[string]string{
		"host":                 signHost,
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
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return ObjectInfo{}, &StatusError{Op: "PUT", StatusCode: resp.StatusCode, S3Code: parseS3ErrorCode(snippet)}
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
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		_ = resp.Body.Close()
		return nil, &StatusError{Op: "GET", StatusCode: resp.StatusCode, S3Code: parseS3ErrorCode(snippet)}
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
		return ObjectInfo{}, &StatusError{Op: "HEAD", StatusCode: resp.StatusCode}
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
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		_ = resp.Body.Close()
		return nil, ObjectInfo{}, &StatusError{Op: "GET_RANGE", StatusCode: resp.StatusCode, S3Code: parseS3ErrorCode(snippet)}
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
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return &StatusError{Op: "DELETE", StatusCode: resp.StatusCode, S3Code: parseS3ErrorCode(snippet)}
	}
	return nil
}

// Probe verifies bucket reachability and credentials with a signed HEAD bucket request.
func (s *S3Store) Probe(ctx context.Context) error {
	targetURL := s.bucketURL()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, targetURL.String(), nil)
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
		return os.ErrNotExist
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &StatusError{Op: "HEAD_BUCKET", StatusCode: resp.StatusCode}
	}
	return nil
}

// ClassifyError maps a blob/storage error into a bounded, non-sensitive diagnostic reason.
func ClassifyError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, os.ErrNotExist) {
		return "bucket_or_object_not_found"
	}
	if errors.Is(err, os.ErrPermission) {
		return "permission_denied"
	}
	var stErr *StatusError
	if errors.As(err, &stErr) {
		switch stErr.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return "access_denied"
		case http.StatusNotFound:
			return "bucket_or_object_not_found"
		default:
			return "s3_http_error"
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return "network_or_dns"
	}
	return "storage_io_error"
}
