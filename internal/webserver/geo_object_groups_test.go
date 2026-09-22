package webserver

import "testing"

// TestReadGeoObjectGroupColorBody mirrors TestReadLayerColorBody:
// readGeoObjectGroupColorBody is readLayerColorBody's exact counterpart for
// geo object groups, both built on the shared readColorBody (see
// testColorBodyReader, in map_layers_test.go).
func TestReadGeoObjectGroupColorBody(t *testing.T) {
	t.Parallel()

	testColorBodyReader(t, readGeoObjectGroupColorBody)
}
