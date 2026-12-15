// Package s3store uploads plugin artifacts to an S3-compatible store using
// SigV4-signed PUT requests (path-style addressing: /{bucket}/{key}).
//
// The signing implementation mirrors the AWS SigV4 spec for S3: signed headers
// content-type, host, x-amz-content-sha256, x-amz-date. After a successful PUT
// the object is fetched back over its public URL and byte-compared, so a
// silent write failure can never pass unnoticed.
package s3store

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/POFK/template-moon/scripts/moonrepo-plugins-sync/internal/checksum"
)

const (
	service     = "s3"
	timeFormat  = "20060102T150405Z"
	dateFormat  = "20060102"
	contentType = "application/octet-stream"
	algorithm   = "AWS4-HMAC-SHA256"
)

// Store is an S3-compatible destination.
type Store struct {
	Endpoint  string
	Bucket    string
	Prefix    string
	Region    string
	AccessKey string
	SecretKey string
	Client    *http.Client
}

// New returns a Store using a proxy-aware client (honours HTTPS_PROXY /
// NO_PROXY from the environment).
func New(endpoint, bucket, prefix, region, accessKey, secretKey string) *Store {
	return &Store{
		Endpoint:  strings.TrimRight(endpoint, "/"),
		Bucket:    bucket,
		Prefix:    strings.Trim(prefix, "/"),
		Region:    region,
		AccessKey: accessKey,
		SecretKey: secretKey,
		Client: &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				DialContext:           nil, // use default dialer
				TLSHandshakeTimeout:   15 * time.Second,
				ResponseHeaderTimeout: 60 * time.Second,
			},
		},
	}
}

// ObjectKey returns the S3 object key for a plugin artifact.
func (s *Store) ObjectKey(plugin, version string) string {
	return fmt.Sprintf("%s/%s-v%s.wasm", s.Prefix, plugin, version)
}

// PublicURL returns the unauthenticated read URL for a plugin artifact.
func (s *Store) PublicURL(plugin, version string) string {
	return fmt.Sprintf("%s/%s/%s", s.Endpoint, s.Bucket, s.ObjectKey(plugin, version))
}

// Put uploads data as a SigV4-signed PUT to the given object key, then reads
// the object back over its public URL and byte-compares it.
func (s *Store) Put(ctx context.Context, key string, data []byte) error {
	if err := s.put(ctx, key, data); err != nil {
		return err
	}
	return s.readBack(ctx, key, data)
}

func (s *Store) put(ctx context.Context, key string, data []byte) error {
	objectPath := "/" + s.Bucket + "/" + key
	fullURL := s.Endpoint + objectPath

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, fullURL, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("build PUT: %w", err)
	}
	s.applySigV4(req, objectPath, data, time.Now())

	resp, err := s.Client.Do(req)
	if err != nil {
		return fmt.Errorf("PUT %s: %w", fullURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("PUT %s: %s %s", fullURL, resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

func (s *Store) readBack(ctx context.Context, key string, want []byte) error {
	fullURL := fmt.Sprintf("%s/%s/%s", s.Endpoint, s.Bucket, key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return fmt.Errorf("build read-back: %w", err)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return fmt.Errorf("read-back %s: %w", fullURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("read-back %s: %s", fullURL, resp.Status)
	}
	got, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read-back body: %w", err)
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("read-back mismatch for %s: uploaded %d bytes but store returned %d",
			fullURL, len(want), len(got))
	}
	return nil
}

// Get fetches an object over its public URL (unauthenticated read).
func (s *Store) Get(ctx context.Context, key string) ([]byte, error) {
	fullURL := fmt.Sprintf("%s/%s/%s", s.Endpoint, s.Bucket, key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build GET: %w", err)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", fullURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", fullURL, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// applySigV4 signs req in place for a PUT of data to objectPath.
func (s *Store) applySigV4(req *http.Request, objectPath string, data []byte, now time.Time) {
	u, err := url.Parse(s.Endpoint)
	if err != nil {
		// Endpoint was validated upstream; fall back to the request host.
		u = &url.URL{Host: req.Host}
	}
	host := u.Host
	amzDate := now.UTC().Format(timeFormat)
	dateStamp := now.UTC().Format(dateFormat)
	payloadHash := checksum.Hex(data)

	headers := map[string]string{
		"content-type":         contentType,
		"host":                 host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)

	var canonicalHeaders strings.Builder
	for _, n := range names {
		canonicalHeaders.WriteString(n)
		canonicalHeaders.WriteString(":")
		canonicalHeaders.WriteString(headers[n])
		canonicalHeaders.WriteString("\n")
	}
	signedHeaders := strings.Join(names, ";")

	canonicalRequest := strings.Join([]string{
		http.MethodPut,
		objectPath,
		"", // no query string
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := strings.Join([]string{dateStamp, s.Region, service, "aws4_request"}, "/")
	stringToSign := strings.Join([]string{
		algorithm,
		amzDate,
		scope,
		checksum.Hex([]byte(canonicalRequest)),
	}, "\n")

	signingKey := signingKey(s.SecretKey, dateStamp, s.Region, service)
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("Authorization", fmt.Sprintf(
		"%s Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		algorithm, s.AccessKey, scope, signedHeaders, signature))
}

// signingKey derives the SigV4 signing key: HMAC chain over date, region,
// service and the "aws4_request" terminator.
func signingKey(secret, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}
