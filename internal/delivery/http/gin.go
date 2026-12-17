package http

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

// newEngine returns a Gin engine that routes like the http.ServeMux it
// replaced: matching on escaped path segments, answering 405 with an Allow
// header for a known path, and never redirecting. Handlers stay plain
// http.Handlers reading r.PathValue, so the MCP server can keep calling them
// in-process.
func newEngine() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)

	engine := gin.New()
	engine.HandleMethodNotAllowed = true
	engine.RedirectTrailingSlash = false
	engine.RedirectFixedPath = false
	engine.UseEscapedPath = true
	engine.UnescapePathValues = true
	engine.Use(copyPathValues)

	// No handler asks Gin for the client IP; requestlog works it out from
	// TrustedProxies. Trusting none keeps c.ClientIP from ever believing a
	// forwarded header.
	_ = engine.SetTrustedProxies(nil)

	return engine
}

// copyPathValues hands Gin's path parameters to the request, where handlers
// read them with r.PathValue.
func copyPathValues(c *gin.Context) {
	for _, p := range c.Params {
		c.Request.SetPathValue(p.Key, p.Value)
	}
}

// fromMiddleware turns stdlib middleware into a Gin handler. The chain goes
// on, with the request the middleware passed along, only if the middleware
// calls its next handler; otherwise it has answered and the chain stops.
func fromMiddleware(middleware func(http.Handler) http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		passed := false

		middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			passed = true
			c.Request = r
			c.Next()
		})).ServeHTTP(c.Writer, c.Request)

		if !passed {
			c.Abort()
		}
	}
}

// routeGroup registers http.Handlers on a Gin router. get also answers HEAD,
// as a "GET" ServeMux pattern did.
type routeGroup struct {
	gin.IRouter
}

func (g routeGroup) get(path string, h http.Handler) {
	g.GET(path, gin.WrapH(h))
	g.HEAD(path, gin.WrapH(h))
}

func (g routeGroup) post(path string, h http.Handler) {
	g.POST(path, gin.WrapH(h))
}

func (g routeGroup) put(path string, h http.Handler) {
	g.PUT(path, gin.WrapH(h))
}

func (g routeGroup) patch(path string, h http.Handler) {
	g.PATCH(path, gin.WrapH(h))
}

func (g routeGroup) delete(path string, h http.Handler) {
	g.DELETE(path, gin.WrapH(h))
}

// any registers h for every method, leaving method checks to the handler.
func (g routeGroup) any(path string, h http.Handler) {
	g.Any(path, gin.WrapH(h))
}

// tileOrSPA is the NoRoute fallback. A path below
// "/maps/{id}/version/{version}/" is a tile file and goes to tile, with id,
// version and filepath set as path values; anything else goes to the SPA.
func tileOrSPA(tile, spa http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Gin presets 404 before running NoRoute; a handler that writes
		// without calling WriteHeader must still answer 200.
		c.Status(http.StatusOK)

		values, ok := tilePathValues(c.Request.URL.EscapedPath())
		if !ok {
			spa.ServeHTTP(c.Writer, c.Request)
			return
		}

		for key, value := range values {
			c.Request.SetPathValue(key, value)
		}

		tile.ServeHTTP(c.Writer, c.Request)
	}
}

// tilePathValues splits an escaped "/maps/{id}/version/{version}/{filepath...}"
// into its unescaped values. ok is false for any other shape, an empty id or
// version, or a segment that doesn't unescape.
func tilePathValues(escapedPath string) (values map[string]string, ok bool) {
	rest, ok := strings.CutPrefix(escapedPath, "/maps/")
	if !ok {
		return nil, false
	}

	segments := strings.SplitN(rest, "/", 4)
	if len(segments) != 4 || segments[1] != "version" || segments[0] == "" || segments[2] == "" {
		return nil, false
	}

	id, errID := url.PathUnescape(segments[0])
	version, errVersion := url.PathUnescape(segments[2])
	filepath, errFile := url.PathUnescape(segments[3])

	if errID != nil || errVersion != nil || errFile != nil {
		return nil, false
	}

	return map[string]string{"id": id, "version": version, "filepath": filepath}, true
}
