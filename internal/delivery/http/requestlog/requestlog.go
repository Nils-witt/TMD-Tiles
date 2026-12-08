// Package requestlog logs every HTTP request with its client IP, method, path,
// acting user and response status.
package requestlog

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
)

type userKey struct{}

// Middleware logs one line per request served by next. The user is whoever
// the auth middleware further in authenticated (see SetUser), "" if anonymous.
// Only the path is logged, never the query, which may carry a ?token=.
func Middleware(logger *slog.Logger, trustedProxies []*net.IPNet, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		user := new(atomic.Pointer[string])
		rec := &statusRecorder{ResponseWriter: w}

		next.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))

		var username string
		if u := user.Load(); u != nil {
			username = *u
		}

		logger.InfoContext(r.Context(), "http request",
			slog.String("ip", httputil.ClientIP(r, trustedProxies).String()),
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.String("user", username),
			slog.Int("status", rec.status()),
			slog.Duration("duration", time.Since(start)),
		)
	})
}

// SetUser records username as the user the request in ctx acts as. It does
// nothing outside a request served by Middleware.
func SetUser(ctx context.Context, username string) {
	if user, ok := ctx.Value(userKey{}).(*atomic.Pointer[string]); ok {
		user.Store(&username)
	}
}

// statusRecorder keeps the first status written. Hijack and Flush are for
// wrappers that type-assert the writer they wrap instead of unwrapping it, as
// Gin's does in front of every handler; Unwrap lets http.ResponseController
// reach the rest of the writer underneath.
type statusRecorder struct {
	http.ResponseWriter

	code int
}

func (w *statusRecorder) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
	}

	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Write(b []byte) (int, error) {
	if w.code == 0 {
		w.code = http.StatusOK
	}

	return w.ResponseWriter.Write(b)
}

// ReadFrom keeps the underlying writer's sendfile path for served tiles.
func (w *statusRecorder) ReadFrom(src io.Reader) (int64, error) {
	if w.code == 0 {
		w.code = http.StatusOK
	}

	if rf, ok := w.ResponseWriter.(io.ReaderFrom); ok {
		return rf.ReadFrom(src)
	}

	return io.Copy(w.ResponseWriter, src)
}

// Hijack hands the connection to a WebSocket upgrade. It fails with
// http.ErrNotSupported when the writer underneath can't be hijacked.
func (w *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err != nil {
		return nil, nil, fmt.Errorf("requestlog: hijack: %w", err)
	}

	// The handler now writes to the connection itself, for this server only
	// to switch protocols. An upgrade that wrote its 101 through
	// WriteHeader has set the status already.
	if w.code == 0 {
		w.code = http.StatusSwitchingProtocols
	}

	return conn, rw, nil
}

// FlushError is what http.ResponseController calls, so a writer underneath
// that can't flush reports it.
func (w *statusRecorder) FlushError() error {
	// Flushing sends the headers, with 200 unless a status was written.
	if w.code == 0 {
		w.code = http.StatusOK
	}

	if err := http.NewResponseController(w.ResponseWriter).Flush(); err != nil {
		return fmt.Errorf("requestlog: flush: %w", err)
	}

	return nil
}

// Flush serves Gin's writer, which flushes only through an http.Flusher and
// otherwise drops the call. http.Flusher has no way to report an error; a
// writer that can't flush sends the output when the handler returns.
func (w *statusRecorder) Flush() {
	_ = w.FlushError()
}

func (w *statusRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// status defaults to 200, which net/http sends for a handler that wrote
// nothing.
func (w *statusRecorder) status() int {
	if w.code == 0 {
		return http.StatusOK
	}

	return w.code
}
