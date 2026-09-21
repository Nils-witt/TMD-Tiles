package webserver

import "testing"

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
