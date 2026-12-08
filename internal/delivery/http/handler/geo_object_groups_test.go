package handler

import "testing"

func TestReadGeoObjectGroupColorBody(t *testing.T) {
	t.Parallel()

	testColorBodyReader(t, readGeoObjectGroupColorBody)
}
