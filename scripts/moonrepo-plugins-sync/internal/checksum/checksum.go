// Package checksum provides SHA-256 helpers and WebAssembly format checks.
package checksum

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
)

// wasmHeader is the WebAssembly binary header: the "\0asm" magic followed by
// version 1 (little-endian).
var wasmHeader = []byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}

// Hex returns the lowercase hex-encoded SHA-256 digest of data.
func Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// IsWasm reports whether data begins with a valid WebAssembly binary header.
// It catches truncated downloads and HTML error pages that would otherwise be
// mistaken for a plugin artifact.
func IsWasm(data []byte) bool {
	return len(data) >= len(wasmHeader) && bytes.Equal(data[:len(wasmHeader)], wasmHeader)
}
