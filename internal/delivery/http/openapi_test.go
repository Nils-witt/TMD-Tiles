package http

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/google/uuid"
	"nilswitt.dev/tmd-kit/buildinfo"
	"nilswitt.dev/tmd-kit/health"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/docs"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/kittokens"
	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

// pathParam matches a parameter in either syntax, so that routes and spec
// paths compare by shape: the names may differ ("{id}" against ":username").
var pathParam = regexp.MustCompile(`\{[^}]+\}|:[^/]+|\*[^/]+`)

// servedByFallback are the documented operations the NoRoute fallback
// (tileOrSPA) answers rather than a route.
var servedByFallback = map[string]bool{
	"GET /maps/{}/version/{}/{}": true,
	"GET /ui/":                   true,
}

// undocumented are the routes the spec leaves out on purpose, with the reason.
var undocumented = map[string]string{
	"GET /maps/{}/version/{}": "registered only so that a bare version isn't redirected; " +
		"it is a directory, which the tile file handler answers with 404",
}

// TestOpenAPICoversRoutes keeps the spec in step with the route table: every
// route is documented with its method, and every documented operation exists.
// A route registered for every method (routeGroup.any) only has to be
// documented with one: its handler picks the methods it answers.
func TestOpenAPICoversRoutes(t *testing.T) {
	t.Parallel()

	documented := documentedOperations(t)
	routed, anyMethod := routedOperations(t)

	documentedPaths := map[string]bool{}
	for op := range documented {
		documentedPaths[operationPath(op)] = true
	}

	for _, path := range sortedKeys(anyMethod) {
		if !documentedPaths[path] {
			t.Errorf("route %s (any method) is not in openapi.yaml", path)
		}
	}

	for _, op := range sortedKeys(routed) {
		if !anyMethod[operationPath(op)] && !documented[op] && undocumented[op] == "" {
			t.Errorf("route %s is not in openapi.yaml", op)
		}
	}

	for _, op := range sortedKeys(documented) {
		if !routed[op] && !anyMethod[operationPath(op)] && !servedByFallback[op] {
			t.Errorf("openapi.yaml documents %s, which no route serves", op)
		}
	}
}

// documentedOperations lists the spec's operations as "METHOD /path/{}".
func documentedOperations(t *testing.T) map[string]bool {
	t.Helper()

	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(docs.Spec(), &spec); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}

	documented := map[string]bool{}

	for path, item := range spec.Paths {
		for key := range item {
			switch key {
			case "parameters", "summary", "description", "servers":
				continue
			}

			documented[strings.ToUpper(key)+" "+pathParam.ReplaceAllString(path, "{}")] = true
		}
	}

	return documented
}

// routedOperations lists the route table as "METHOD /path/{}" and the paths
// registered for every method. The token services get no database: building
// the routes doesn't touch it.
func routedOperations(t *testing.T) (routed, anyMethod map[string]bool) {
	t.Helper()

	services, err := kittokens.NewServices(nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewServices: %v", err)
	}

	engine := newRouteTable(Deps{
		Ready:  health.NewReadiness("test"),
		Status: health.NewStatus(buildinfo.Info{Version: "v1.0.0"}, "test"),
		Hub:    events.NewHub(), SPA: http.NotFoundHandler(), ServerUUID: uuid.New(),
		Tokens: services, Replica: http.NotFoundHandler(),
	})

	routed, anyMethod = map[string]bool{}, map[string]bool{}

	for _, route := range engine.Routes() {
		path := pathParam.ReplaceAllString(route.Path, "{}")

		switch route.Method {
		case http.MethodHead:
			// HEAD comes with every GET; the spec documents the GET.
			continue
		case http.MethodConnect:
			// Only routeGroup.any registers CONNECT.
			anyMethod[path] = true
		}

		routed[route.Method+" "+path] = true
	}

	return routed, anyMethod
}

func operationPath(op string) string {
	_, path, _ := strings.Cut(op, " ")

	return path
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}

// TestOpenAPIRefsResolve catches a $ref to a component the spec lacks, which
// tools reading the spec reject.
func TestOpenAPIRefsResolve(t *testing.T) {
	t.Parallel()

	var spec struct {
		Components map[string]map[string]any `yaml:"components"`
	}
	if err := yaml.Unmarshal(docs.Spec(), &spec); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}

	ref := regexp.MustCompile(`\$ref: "#/components/([^/]+)/([^"]+)"`)
	for _, m := range ref.FindAllStringSubmatch(string(docs.Spec()), -1) {
		if _, ok := spec.Components[m[1]][m[2]]; !ok {
			t.Errorf("$ref to missing component %s/%s", m[1], m[2])
		}
	}
}
