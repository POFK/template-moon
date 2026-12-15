// Package protosrc extracts proto's built-in plugin locator table from a
// checked-out proto source tree.
//
// The table lives in crates/core/src/config.rs as a sequence of
// tools.insert / backends.insert calls pairing an Id::raw tool id with a
// find_debug_locator_with_fallback("<plugin>", "<version>") locator. Parsing
// it gives the authoritative tool -> plugin -> version mapping of the proto
// release the source tree was tagged at, which is what air-gap setups need in
// order to keep .prototools mirror URLs and the sync config honest.
package protosrc

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// Default download base and OCI host, overridable per call.
const (
	DefaultSourceBase = "https://github.com/moonrepo/plugins/releases/download"
	DefaultOCIHost    = "ghcr.io"
)

// Entry is one parsed plugin locator plus its derived download URLs.
type Entry struct {
	Tool    string `json:"tool"`
	Plugin  string `json:"plugin"`
	Version string `json:"version"`
	URL     string `json:"url"`
	OCI     string `json:"oci"`
}

// Set is the parsed plugin set of one proto source tree.
type Set struct {
	Version      string  `json:"proto_version"`
	CrateVersion string  `json:"crate_version,omitempty"`
	Tools        []Entry `json:"tools"`
	Backends     []Entry `json:"backends"`
}

// locatorRe matches both insert shapes, e.g.
//
//	tools.insert(
//	    Id::raw("go"),
//	    find_debug_locator_with_fallback("go_tool", "0.17.0"),
//	);
var locatorRe = regexp.MustCompile(
	`(?s)(tools|backends)\.insert\(\s*Id::raw\((?:"([^"]+)"|[a-zA-Z_]+)\),\s*find_debug_locator_with_fallback\("([^"]+)", "([^"]+)"\),?\s*\)`,
)

var crateVersionRe = regexp.MustCompile(`(?m)^version = "([^"]+)"`)

// Parse reads the locator table from root (a proto source tree). version is
// the authoritative proto version (caller-supplied, e.g. from nix); base and
// ociHost override the default URL construction and may be empty.
func Parse(root, version, base, ociHost string) (*Set, error) {
	if base == "" {
		base = DefaultSourceBase
	}
	if ociHost == "" {
		ociHost = DefaultOCIHost
	}
	configPath := filepath.Join(root, "crates", "core", "src", "config.rs")
	src, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("read proto source: %w", err)
	}
	matches := locatorRe.FindAllStringSubmatch(string(src), -1)
	if len(matches) == 0 {
		return nil, fmt.Errorf("no plugin locators parsed from %s: pattern drift?", configPath)
	}
	out := &Set{Version: version}
	for _, m := range matches {
		e := Entry{
			Tool:    m[2], // empty when the id is a loop variable
			Plugin:  m[3],
			Version: m[4],
			URL:     fmt.Sprintf("%s/%s-v%s/%s.wasm", base, m[3], m[4], m[3]),
			OCI:     fmt.Sprintf("registry://%s/moonrepo/%s:%s", ociHost, m[3], m[4]),
		}
		if m[1] == "backends" {
			out.Backends = append(out.Backends, e)
		} else {
			out.Tools = append(out.Tools, e)
		}
	}
	if core, err := os.ReadFile(filepath.Join(root, "crates", "core", "Cargo.toml")); err == nil {
		if m := crateVersionRe.FindSubmatch(core); m != nil {
			out.CrateVersion = string(m[1])
		}
	}
	return out, nil
}
