package requestlog

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"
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

func TestMiddlewareWebSocketUpgrade(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	upgrade := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}

		_ = c.Close(websocket.StatusNormalClosure, "")
	})

	srv := httptest.NewServer(Middleware(slog.New(slog.NewJSONHandler(&buf, nil)), nil, upgrade))
	t.Cleanup(srv.Close)

	c, resp, err := websocket.Dial(t.Context(), srv.URL, nil)
	if err != nil {
		t.Fatalf("dial through the middleware: %v", err)
	}

	if resp.Body != nil {
		_ = resp.Body.Close()
	}

	_ = c.CloseNow()
}
