package middleware

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// plainTransport disables the client's automatic gzip handling so the tests see the raw wire format.
var plainTransport = &http.Transport{DisableCompression: true}

func gunzip(t *testing.T, data []byte) string {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("gunzip: %v", err)
	}
	return string(out)
}

func TestAcceptsGzip(t *testing.T) {
	tests := []struct {
		header string
		want   bool
	}{
		{"", false},
		{"gzip", true},
		{"GZIP", true},
		{"br, gzip;q=0.5", true},
		{"gzip;q=0", false},
		{"gzip;q=0.0", false},
		{"identity", false},
		{"*", true},
		{"*;q=0", false},
		{"gzip;q=0, *", false}, // explicit gzip refusal beats the wildcard
		{"*;q=0, gzip", true},  // explicit gzip acceptance beats the wildcard refusal
	}
	for _, tt := range tests {
		if got := acceptsGzip(tt.header); got != tt.want {
			t.Errorf("acceptsGzip(%q) = %v, want %v", tt.header, got, tt.want)
		}
	}
}

func TestIsCompressibleType(t *testing.T) {
	tests := []struct {
		contentType string
		want        bool
	}{
		{"application/json", true},
		{"application/json; charset=utf-8", true},
		{"text/plain", true},
		{"application/problem+json", true},
		{"image/png", false},
		{"application/pdf", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := isCompressibleType(tt.contentType); got != tt.want {
			t.Errorf("isCompressibleType(%q) = %v, want %v", tt.contentType, got, tt.want)
		}
	}
}

func TestGzipHandlerCompressesJSONWhenAccepted(t *testing.T) {
	const payload = `{"message":"hello hello hello hello hello hello"}`
	handler := Gzip(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "45") // must be dropped once the body is compressed
		_, _ = io.WriteString(w, payload)
	}))
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set("Accept-Encoding", "gzip")
	res, err := plainTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	if got := res.Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if got := res.Header.Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("Vary = %q, want Accept-Encoding", got)
	}
	raw := mustReadAll(t, res)
	// The stale uncompressed length (45) must not survive. net/http may set the compressed length itself,
	// so any Content-Length present has to match the bytes on the wire.
	if got := res.Header.Get("Content-Length"); got != "" && got != strconv.Itoa(len(raw)) {
		t.Fatalf("Content-Length = %q, want %d (the compressed size) or absent", got, len(raw))
	}
	if got := gunzip(t, raw); got != payload {
		t.Fatalf("decompressed body = %q, want %q", got, payload)
	}
}

func TestGzipHandlerLeavesResponseUnchangedWithoutAcceptEncoding(t *testing.T) {
	const payload = `{"ok":true}`
	handler := Gzip(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, payload)
	}))
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	res, err := plainTransport.RoundTrip(mustRequest(t, srv.URL, ""))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	if got := res.Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q, want none", got)
	}
	raw, _ := io.ReadAll(res.Body)
	if string(raw) != payload {
		t.Fatalf("body = %q, want %q", raw, payload)
	}
}

func TestGzipHandlerSkipsBinaryContent(t *testing.T) {
	handler := Gzip(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("\x89PNG-binary"))
	}))
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	res, err := plainTransport.RoundTrip(mustRequest(t, srv.URL, "gzip"))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	if got := res.Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q for image/png, want none", got)
	}
}

func TestGzipHandlerSniffsTypeWhenHandlerSetsNone(t *testing.T) {
	handler := Gzip(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("<html><body>text</body></html>", 20))
	}))
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	res, err := plainTransport.RoundTrip(mustRequest(t, srv.URL, "gzip"))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	if got := res.Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q for sniffed text/html, want gzip", got)
	}
}

func TestGzipHandlerKeepsNoContentResponsesUncompressed(t *testing.T) {
	handler := Gzip(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNoContent)
	}))
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	res, err := plainTransport.RoundTrip(mustRequest(t, srv.URL, "gzip"))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	if got := res.Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q for 204, want none", got)
	}
}

func mustRequest(t *testing.T, url, acceptEncoding string) *http.Request {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if acceptEncoding != "" {
		req.Header.Set("Accept-Encoding", acceptEncoding)
	}
	return req
}

func mustReadAll(t *testing.T, res *http.Response) []byte {
	t.Helper()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return data
}
