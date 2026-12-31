package middleware

import (
	"compress/gzip"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// gzipLevel trades CPU for ratio. DefaultCompression (6) is the standard balance;
// the API returns small JSON bodies, where higher levels cost CPU for little gain.
const gzipLevel = gzip.DefaultCompression

// gzipWriterPool reuses gzip writers. A gzip.Writer allocates a large flate state,
// so pooling avoids per-request allocations under load.
var gzipWriterPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzipLevel) // only fails for an invalid level
		return w
	},
}

// Gzip compresses responses with gzip when the client accepts it and the
// response is a compressible text type. Everything else is passed through unchanged.
func Gzip(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The response depends on Accept-Encoding even when this request is not compressed,
		// so caches must key on it.
		w.Header().Add("Vary", "Accept-Encoding")

		if !acceptsGzip(r.Header.Get("Accept-Encoding")) {
			next.ServeHTTP(w, r)
			return
		}

		gw := &gzipResponseWriter{ResponseWriter: w}
		defer gw.close()
		next.ServeHTTP(gw, r)
	})
}

// acceptsGzip reports whether an Accept-Encoding header allows gzip (RFC 9110 §12.5.3).
// An explicit gzip entry wins over a "*" wildcard; q=0 means the coding is refused.
func acceptsGzip(acceptEncoding string) bool {
	const notListed = -1.0
	gzipQ, wildcardQ := notListed, notListed

	for _, part := range strings.Split(acceptEncoding, ",") {
		coding, params, _ := strings.Cut(part, ";")
		coding = strings.ToLower(strings.TrimSpace(coding))
		if coding != "gzip" && coding != "*" {
			continue
		}

		q := 1.0
		for _, param := range strings.Split(params, ";") {
			key, value, ok := strings.Cut(strings.TrimSpace(param), "=")
			if !ok || !strings.EqualFold(strings.TrimSpace(key), "q") {
				continue
			}
			if parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
				q = parsed
			}
		}

		if coding == "gzip" {
			gzipQ = q
		} else {
			wildcardQ = q
		}
	}

	if gzipQ != notListed {
		return gzipQ > 0
	}
	return wildcardQ > 0
}

// isCompressibleType reports whether a Content-Type is text-based and worth compressing.
// Binary types such as images or PDFs are already compressed or do not shrink.
func isCompressibleType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	switch {
	case strings.HasPrefix(mediaType, "text/"),
		mediaType == "application/json",
		mediaType == "application/javascript",
		mediaType == "application/xml",
		strings.HasSuffix(mediaType, "+json"),
		strings.HasSuffix(mediaType, "+xml"):
		return true
	default:
		return false
	}
}

// gzipResponseWriter decides on the first WriteHeader or Write whether to compress,
// based on the status code and Content-Type the handler set.
type gzipResponseWriter struct {
	http.ResponseWriter
	decided bool
	gz      *gzip.Writer // nil when the response is passed through uncompressed
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	if w.decided {
		return
	}
	w.decided = true

	header := w.Header()
	hasBody := code >= 200 && code != http.StatusNoContent && code != http.StatusNotModified
	if hasBody && isCompressibleType(header.Get("Content-Type")) {
		header.Del("Content-Length") // the compressed length is unknown until the end
		header.Set("Content-Encoding", "gzip")

		gz := gzipWriterPool.Get().(*gzip.Writer)
		gz.Reset(w.ResponseWriter)
		w.gz = gz
	}

	w.ResponseWriter.WriteHeader(code)
}

func (w *gzipResponseWriter) Write(p []byte) (int, error) {
	if !w.decided {
		// Mirror net/http: sniff the type when the handler did not set one, so text is still compressed.
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", http.DetectContentType(p))
		}
		w.WriteHeader(http.StatusOK)
	}
	if w.gz != nil {
		return w.gz.Write(p)
	}
	return w.ResponseWriter.Write(p)
}

// Flush sends buffered data to the client. grpc-gateway flushes through http.ResponseController,
// so the wrapper must forward it or streamed responses would stall.
func (w *gzipResponseWriter) Flush() {
	if !w.decided {
		w.WriteHeader(http.StatusOK)
	}
	if w.gz != nil {
		_ = w.gz.Flush()
	}
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// close writes the gzip trailer and returns the writer to the pool.
func (w *gzipResponseWriter) close() {
	if w.gz == nil {
		return
	}
	_ = w.gz.Close()
	w.gz.Reset(io.Discard)
	gzipWriterPool.Put(w.gz)
	w.gz = nil
}
