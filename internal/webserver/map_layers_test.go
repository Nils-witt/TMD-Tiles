package webserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateGeoJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{name: "feature collection", body: `{"type":"FeatureCollection","features":[]}`},
		{name: "feature", body: `{"type":"Feature","geometry":null,"properties":{}}`},
		{name: "bare point", body: `{"type":"Point","coordinates":[1,2]}`},
		{name: "geometry collection", body: `{"type":"GeometryCollection","geometries":[]}`},
		{name: "surrounding whitespace", body: " \n{\"type\":\"Polygon\",\"coordinates\":[]}\n"},
		{name: "empty body", body: "", wantErr: true},
		{name: "not json", body: "not json", wantErr: true},
		{name: "truncated json", body: `{"type":"FeatureCollection"`, wantErr: true},
		{name: "json array", body: `[1,2,3]`, wantErr: true},
		{name: "json string", body: `"FeatureCollection"`, wantErr: true},
		{name: "missing type", body: `{"features":[]}`, wantErr: true},
		{name: "unknown type", body: `{"type":"Topology"}`, wantErr: true},
		{name: "type is not a string", body: `{"type":5}`, wantErr: true},
		{name: "lower-case type", body: `{"type":"featurecollection"}`, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := validateGeoJSON([]byte(tc.body))
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateGeoJSON(%q) error = %v, wantErr %v", tc.body, err, tc.wantErr)
			}
		})
	}
}

func TestReadLayerColorBody(t *testing.T) {
	t.Parallel()

	testColorBodyReader(t, readLayerColorBody)
}

// testColorBodyReader exercises read against the shared rules readColorBody
// enforces (see readLayerColorBody/readGeoObjectGroupColorBody, its two
// callers): a JSON object with a "#rrggbb" (or null) "color" field.
func testColorBodyReader(t *testing.T, read func(http.ResponseWriter, *http.Request) (*string, bool)) {
	t.Helper()

	color := "#1976d2"

	tests := []struct {
		name      string
		body      string
		want      *string
		wantOK    bool
		wantError int
	}{
		{name: "color", body: `{"color":"#1976d2"}`, want: &color, wantOK: true},
		{name: "upper case is lowered", body: `{"color":"#1976D2"}`, want: &color, wantOK: true},
		{name: "null removes", body: `{"color":null}`, wantOK: true},
		{name: "missing color", body: `{}`, wantError: http.StatusBadRequest},
		{name: "not json", body: `nope`, wantError: http.StatusBadRequest},
		{name: "not an object", body: `"#1976d2"`, wantError: http.StatusBadRequest},
		{name: "number", body: `{"color":5}`, wantError: http.StatusBadRequest},
		{name: "invalid color", body: `{"color":"blue"}`, wantError: http.StatusBadRequest},
		{name: "empty color", body: `{"color":""}`, wantError: http.StatusBadRequest},
		{name: "too large", body: `{"color":"` + strings.Repeat("a", 2<<10) + `"}`, wantError: http.StatusBadRequest},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/color", strings.NewReader(tc.body))

			got, ok := read(rec, req)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (status %d)", ok, tc.wantOK, rec.Code)
			}

			if !ok {
				if rec.Code != tc.wantError {
					t.Fatalf("status = %d, want %d", rec.Code, tc.wantError)
				}

				return
			}

			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("color = %v, want %v", got, tc.want)
			}
		})
	}
}
