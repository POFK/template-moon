// Package fetch downloads plugin artifacts from GitHub releases.
//
// The HTTP client honours HTTPS_PROXY / https_proxy and NO_PROXY / no_proxy
// from the environment (Go's http.ProxyFromEnvironment), so the same binary
// works through a proxy for GitHub and direct to a LAN S3 endpoint (via
// NO_PROXY) without extra flags.
package fetch

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/POFK/template-moon/scripts/moonrepo-plugins-sync/internal/checksum"
)

const defaultTimeout = 120 * time.Second

// Fetcher downloads plugin .wasm artifacts from a release base URL.
type Fetcher struct {
	Base    string
	Client  *http.Client
	Timeout time.Duration
}

// New returns a Fetcher for the given release base URL, using a proxy-aware
// client with sane per-phase timeouts.
func New(base string) *Fetcher {
	return &Fetcher{
		Base: base,
		Client: &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				DialContext:           (&net.Dialer{Timeout: 30 * time.Second}).DialContext,
				TLSHandshakeTimeout:   15 * time.Second,
				ResponseHeaderTimeout: 60 * time.Second,
			},
		},
		Timeout: defaultTimeout,
	}
}

// Download fetches {Base}/{plugin}-v{version}/{plugin}.wasm, verifies the
// WebAssembly magic bytes, and returns the artifact bytes.
func (f *Fetcher) Download(ctx context.Context, plugin, version string) ([]byte, error) {
	url := fmt.Sprintf("%s/%s-v%s/%s.wasm", f.Base, plugin, version, plugin)
	ctx, cancel := context.WithTimeout(ctx, f.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request for %s: %w", plugin, err)
	}
	req.Header.Set("User-Agent", "moonrepo-plugins-sync")

	resp, err := f.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", plugin, err)
	}
	if !checksum.IsWasm(body) {
		return nil, fmt.Errorf("%s: %s is not a WebAssembly module (magic mismatch); corrupt download or error page", plugin, url)
	}
	return body, nil
}
