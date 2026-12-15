package fetch

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// validWasm is a minimal WebAssembly binary header plus a small body.
var validWasm = append([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}, 0xde, 0xad, 0xbe, 0xef)

func TestDownloadSuccess(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.URL.Path != "/python_tool-v0.16.0/python_tool.wasm" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(validWasm)
	}))
	defer srv.Close()

	f := New(srv.URL)
	got, err := f.Download(context.Background(), "python_tool", "0.16.0")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, validWasm) {
		t.Errorf("Download returned %d bytes, want %d", len(got), len(validWasm))
	}
	if gotPath != "/python_tool-v0.16.0/python_tool.wasm" {
		t.Errorf("requested path = %q", gotPath)
	}
}

func TestDownloadNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()

	f := New(srv.URL)
	if _, err := f.Download(context.Background(), "x_tool", "1.0.0"); err == nil {
		t.Error("expected an error for a 404 response")
	}
}

func TestDownloadRejectsNonWasm(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<!DOCTYPE html><html>error page</html>"))
	}))
	defer srv.Close()

	f := New(srv.URL)
	if _, err := f.Download(context.Background(), "x_tool", "1.0.0"); err == nil {
		t.Error("expected the magic-byte check to reject an HTML body")
	}
}

func TestDownloadHonorsContextCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		// Block until the client disconnects so the handler cannot leak.
		<-r.Context().Done()
	}))
	defer srv.Close()

	f := New(srv.URL)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.Download(ctx, "x_tool", "1.0.0"); err == nil {
		t.Error("expected a cancelled context to abort the download")
	}
}
