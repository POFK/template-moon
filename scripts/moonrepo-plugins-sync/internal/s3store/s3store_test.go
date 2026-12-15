package s3store

import (
	"context"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/POFK/template-moon/scripts/moonrepo-plugins-sync/internal/checksum"
)

// TestSigningKeyKnownAnswer checks the SigV4 signing-key derivation against a
// value computed independently with Python's hmac/hashlib (known-answer test,
// not a self-referential re-implementation).
func TestSigningKeyKnownAnswer(t *testing.T) {
	got := hex.EncodeToString(signingKey(
		"wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", "20150830", "us-east-1", "s3"))
	want := "61c08448a068b7aaaa3bd62d8e7b3c83b7982fcb0cae7650b7334230c1e715b6"
	if got != want {
		t.Errorf("signingKey = %s, want %s", got, want)
	}
}

// TestApplySigV4KnownAnswer exercises the full signing path (canonical request
// + string-to-sign + signature) against an independently computed value.
func TestApplySigV4KnownAnswer(t *testing.T) {
	s := New("https://s3.example", "mybucket", "pre", "us-east-1",
		"AKIDEXAMPLE", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY")
	req, err := http.NewRequest(http.MethodPut, "https://s3.example/mybucket/pre/x.wasm", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.applySigV4(req, "/mybucket/pre/x.wasm", []byte("data"),
		time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC))

	wantAuth := "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20240102/us-east-1/s3/aws4_request, " +
		"SignedHeaders=content-type;host;x-amz-content-sha256;x-amz-date, " +
		"Signature=02f78a15b6b8d7bd177e1ad118cc32b93adee70db66d6a0806515e4b2d361c10"
	if got := req.Header.Get("Authorization"); got != wantAuth {
		t.Errorf("Authorization =\n%s\nwant\n%s", got, wantAuth)
	}
	if got := req.Header.Get("X-Amz-Date"); got != "20240102T030405Z" {
		t.Errorf("X-Amz-Date = %q", got)
	}
	if got := req.Header.Get("X-Amz-Content-Sha256"); got != checksum.Hex([]byte("data")) {
		t.Errorf("X-Amz-Content-Sha256 = %q", got)
	}
	if got := req.Header.Get("Content-Type"); got != "application/octet-stream" {
		t.Errorf("Content-Type = %q", got)
	}
}

func TestObjectKeyAndPublicURL(t *testing.T) {
	s := New("https://s3.example/", "mybucket", "pre", "us-east-1", "ak", "sk")
	if got := s.ObjectKey("python_tool", "0.16.0"); got != "pre/python_tool-v0.16.0.wasm" {
		t.Errorf("ObjectKey = %q", got)
	}
	want := "https://s3.example/mybucket/pre/python_tool-v0.16.0.wasm"
	if got := s.PublicURL("python_tool", "0.16.0"); got != want {
		t.Errorf("PublicURL = %q, want %q", got, want)
	}
}

// TestPutPathStyle verifies Put issues a path-style PUT to /{bucket}/{key}
// (with the separating slash) and that the read-back fetches the same URL.
func TestPutPathStyle(t *testing.T) {
	var putPath, getPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			putPath = r.URL.Path
		case http.MethodGet:
			getPath = r.URL.Path
			_, _ = w.Write([]byte("payload"))
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	s := New(srv.URL, "mybucket", "pre", "us-east-1", "ak", "sk")
	key := s.ObjectKey("go_tool", "0.17.0") // "pre/go_tool-v0.17.0.wasm"
	if err := s.Put(context.Background(), key, []byte("payload")); err != nil {
		t.Fatal(err)
	}
	if want := "/mybucket/pre/go_tool-v0.17.0.wasm"; putPath != want {
		t.Errorf("PUT path = %q, want %q", putPath, want)
	}
	if getPath != putPath {
		t.Errorf("read-back GET path = %q, want %q", getPath, putPath)
	}
}
