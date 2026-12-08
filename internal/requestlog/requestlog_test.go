package requestlog

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
)

const (
	proxyIP    = "10.0.0.1"
	healthPath = "/healthz"
)

func TestMiddleware(t *testing.T) {
	t.Parallel()

	_, proxy, err := net.ParseCIDR(proxyIP + "/32")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		handler    http.HandlerFunc
		target     string
		forwarded  string
		wantStatus float64
		wantUser   string
		wantIP     string
		wantPath   string
	}{
		{
			name:       "explicit status",
			handler:    func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
			target:     "/maps/x",
			wantStatus: http.StatusNotFound,
			wantIP:     proxyIP,
			wantPath:   "/maps/x",
		},
		{
			name: "first status wins",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusCreated)
				w.WriteHeader(http.StatusInternalServerError)
			},
			target:     "/maps",
			wantStatus: http.StatusCreated,
			wantIP:     proxyIP,
			wantPath:   "/maps",
		},
		{
			name:       "implicit 200 from write",
			handler:    func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) },
			target:     healthPath,
			wantStatus: http.StatusOK,
			wantIP:     proxyIP,
			wantPath:   healthPath,
		},
		{
			name:       "nothing written",
			handler:    func(http.ResponseWriter, *http.Request) {},
			target:     healthPath,
			wantStatus: http.StatusOK,
			wantIP:     proxyIP,
			wantPath:   healthPath,
		},
		{
			name: "user set by auth",
			handler: func(w http.ResponseWriter, r *http.Request) {
				SetUser(r.Context(), "alice")
				w.WriteHeader(http.StatusNoContent)
			},
			target:     "/maps/x?token=secret",
			forwarded:  "203.0.113.7",
			wantStatus: http.StatusNoContent,
			wantUser:   "alice",
			wantIP:     "203.0.113.7",
			wantPath:   "/maps/x",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer

			logger := slog.New(slog.NewJSONHandler(&buf, nil))

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.target, nil)
			r.RemoteAddr = proxyIP + ":1234"

			if tt.forwarded != "" {
				r.Header.Set("X-Forwarded-For", tt.forwarded)
			}

			Middleware(logger, []*net.IPNet{proxy}, tt.handler).ServeHTTP(httptest.NewRecorder(), r)

			if strings.Contains(buf.String(), "secret") {
				t.Fatalf("log leaks the query: %s", buf.String())
			}

			var entry map[string]any
			if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
				t.Fatalf("decode log line %q: %v", buf.String(), err)
			}

			want := map[string]any{
				"ip":     tt.wantIP,
				"method": http.MethodGet,
				"path":   tt.wantPath,
				"user":   tt.wantUser,
				"status": tt.wantStatus,
			}
			for key, value := range want {
				if entry[key] != value {
					t.Errorf("%s = %v, want %v", key, entry[key], value)
				}
			}
		})
	}
}

func TestSetUserOutsideMiddleware(t *testing.T) {
	t.Parallel()

	SetUser(t.Context(), "alice")
}

// TestMiddlewareWebSocketUpgrade upgrades through the middleware directly and
// through Gin, as the router serves /ws. Gin's writer type-asserts
// http.Hijacker on the writer it wraps instead of unwrapping it.
func TestMiddlewareWebSocketUpgrade(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	upgrade := func(t *testing.T) http.HandlerFunc {
		t.Helper()

		return func(w http.ResponseWriter, r *http.Request) {
			c, err := websocket.Accept(w, r, nil)
			if err != nil {
				t.Errorf("accept: %v", err)

				return
			}

			_ = c.CloseNow()
		}
	}

	tests := []struct {
		name    string
		handler func(t *testing.T) http.Handler
	}{
		{
			name: "plain handler",
			handler: func(t *testing.T) http.Handler {
				t.Helper()

				return upgrade(t)
			},
		},
		{
			name: "behind gin",
			handler: func(t *testing.T) http.Handler {
				t.Helper()

				engine := gin.New()
				engine.GET("/ws", gin.WrapF(upgrade(t)))

				return engine
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			lines := make(logLines, 1)
			logger := slog.New(slog.NewJSONHandler(lines, nil))

			srv := httptest.NewServer(Middleware(logger, nil, tt.handler(t)))
			t.Cleanup(srv.Close)

			c, resp, err := websocket.Dial(t.Context(), srv.URL+"/ws", nil)
			if err != nil {
				t.Fatalf("dial through the middleware: %v", err)
			}

			if resp.Body != nil {
				_ = resp.Body.Close()
			}

			_ = c.CloseNow()

			if got := lines.next(t)["status"]; got != float64(http.StatusSwitchingProtocols) {
				t.Errorf("status = %v, want %d", got, http.StatusSwitchingProtocols)
			}
		})
	}
}

// TestMiddlewareHijackUnsupported checks that a writer that can't be hijacked
// yields an error, not a panic, and leaves the logged status alone.
func TestMiddlewareHijackUnsupported(t *testing.T) {
	t.Parallel()

	var hijackErr error

	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Fatal("the recorder does not offer Hijack")
		}

		_, _, hijackErr = hj.Hijack()

		w.WriteHeader(http.StatusNotImplemented)
	})

	lines := make(logLines, 1)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ws", nil)

	Middleware(slog.New(slog.NewJSONHandler(lines, nil)), nil, handler).ServeHTTP(httptest.NewRecorder(), r)

	if !errors.Is(hijackErr, http.ErrNotSupported) {
		t.Errorf("hijack error = %v, want http.ErrNotSupported", hijackErr)
	}

	if got := lines.next(t)["status"]; got != float64(http.StatusNotImplemented) {
		t.Errorf("status = %v, want %d", got, http.StatusNotImplemented)
	}
}

// TestMiddlewareFlushBehindGin flushes the way the MCP server's event streams
// do. Gin's writer drops the flush unless the writer it wraps is an
// http.Flusher.
func TestMiddlewareFlushBehindGin(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	engine := gin.New()
	engine.GET("/mcp", gin.WrapF(func(w http.ResponseWriter, _ *http.Request) {
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("flush: %v", err)
		}
	}))

	lines := make(logLines, 1)
	rec := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/mcp", nil)

	Middleware(slog.New(slog.NewJSONHandler(lines, nil)), nil, engine).ServeHTTP(rec, r)

	if !rec.Flushed {
		t.Error("the flush did not reach the underlying writer")
	}

	if got := lines.next(t)["status"]; got != float64(http.StatusOK) {
		t.Errorf("status = %v, want %d", got, http.StatusOK)
	}
}

// logLines hands over the log lines a server goroutine writes, so a test can
// wait for the line the middleware writes after the handler returned.
type logLines chan []byte

func (l logLines) Write(p []byte) (int, error) {
	l <- bytes.Clone(p)

	return len(p), nil
}

func (l logLines) next(t *testing.T) map[string]any {
	t.Helper()

	select {
	case line := <-l:
		var entry map[string]any
		if err := json.Unmarshal(line, &entry); err != nil {
			t.Fatalf("decode log line %q: %v", line, err)
		}

		return entry
	case <-time.After(5 * time.Second):
		t.Fatal("no log line")

		return nil
	}
}
