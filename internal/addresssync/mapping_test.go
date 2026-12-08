package addresssync

import (
	"maps"
	"slices"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

const (
	testStreet = "Hauptstraße"
	testCity   = "Bonn"
	testGroup  = "Map"
)

func TestExternalIDRoundTrip(t *testing.T) {
	t.Parallel()

	serverID, mapID, objectID := uuid.New(), uuid.New(), uuid.New()

	tests := []struct {
		name       string
		externalID string
		wantMap    uuid.UUID
		wantOK     bool
	}{
		{name: "own id", externalID: ExternalID(serverID, mapID, objectID), wantMap: mapID, wantOK: true},
		{name: "other server", externalID: ExternalID(uuid.New(), mapID, objectID)},
		{name: "foreign id", externalID: "import:12"},
		{name: "server prefix only", externalID: ServerPrefix(serverID)},
		{name: "invalid map id", externalID: ServerPrefix(serverID) + "nope:" + objectID.String()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := mapIDFromExternalID(serverID, tt.externalID)
			if ok != tt.wantOK || got != tt.wantMap {
				t.Errorf("mapIDFromExternalID(%q) = (%s, %v), want (%s, %v)", tt.externalID, got, ok, tt.wantMap, tt.wantOK)
			}
		})
	}
}

func TestParseHouseNumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in           string
		wantNumber   int
		wantAddition string
		wantOK       bool
	}{
		{in: "12", wantNumber: 12, wantOK: true},
		{in: "12a", wantNumber: 12, wantAddition: "a", wantOK: true},
		{in: " 7 B ", wantNumber: 7, wantAddition: "B", wantOK: true},
		{in: "3-5", wantNumber: 3, wantAddition: "5", wantOK: true},
		{in: ""},
		{in: "a12"},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()

			number, addition, ok := parseHouseNumber(tt.in)
			if number != tt.wantNumber || addition != tt.wantAddition || ok != tt.wantOK {
				t.Errorf("parseHouseNumber(%q) = (%d, %q, %v), want (%d, %q, %v)",
					tt.in, number, addition, ok, tt.wantNumber, tt.wantAddition, tt.wantOK)
			}
		})
	}
}

func TestSelectStreet(t *testing.T) {
	t.Parallel()

	bonn := Street{ID: uuid.New(), Name: testStreet, City: testCity, District: "Beuel"}
	koeln := Street{ID: uuid.New(), Name: testStreet, City: "Köln", District: "Mitte"}
	longer := Street{ID: uuid.New(), Name: "Hauptstraßenweg", City: testCity, District: "Beuel"}

	tests := []struct {
		name       string
		obj        postgres.GeoObjectRecord
		candidates []Street
		want       uuid.UUID
		wantOK     bool
	}{
		{name: "exact match", obj: postgres.GeoObjectRecord{Street: testStreet, City: testCity}, candidates: []Street{bonn, koeln, longer}, want: bonn.ID, wantOK: true},
		{name: "case insensitive", obj: postgres.GeoObjectRecord{Street: "hauptstraße", City: "bonn", CityDistrict: "BEUEL"}, candidates: []Street{bonn}, want: bonn.ID, wantOK: true},
		{name: "ambiguous without city", obj: postgres.GeoObjectRecord{Street: testStreet}, candidates: []Street{bonn, koeln}},
		{name: "substring only", obj: postgres.GeoObjectRecord{Street: "Haupt"}, candidates: []Street{bonn}},
		{name: "wrong district", obj: postgres.GeoObjectRecord{Street: testStreet, CityDistrict: "Mitte"}, candidates: []Street{bonn}},
		{name: "no candidates", obj: postgres.GeoObjectRecord{Street: testStreet}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := selectStreet(tt.obj, tt.candidates)
			if ok != tt.wantOK || (ok && got.ID != tt.want) {
				t.Errorf("selectStreet = (%s, %v), want (%s, %v)", got.ID, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestSelectHouseNumber(t *testing.T) {
	t.Parallel()

	plain := HouseNumber{ID: uuid.New(), Number: 12}
	withA := HouseNumber{ID: uuid.New(), Number: 12, NumberAddition: new("a")}

	tests := []struct {
		name     string
		addition string
		want     uuid.UUID
		wantOK   bool
	}{
		{name: "no addition", want: plain.ID, wantOK: true},
		{name: "addition", addition: "A", want: withA.ID, wantOK: true},
		{name: "unknown addition", addition: "b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := selectHouseNumber(tt.addition, []HouseNumber{plain, withA})
			if ok != tt.wantOK || (ok && got.ID != tt.want) {
				t.Errorf("selectHouseNumber(%q) = (%s, %v), want (%s, %v)", tt.addition, got.ID, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestDiff(t *testing.T) {
	t.Parallel()

	streetID := uuid.New()
	same := GeoObjectInput{Name: "Same", Group: testGroup, StreetID: streetID, Latitude: 1, Longitude: 2}
	changed := GeoObjectInput{Name: "Changed", Group: testGroup, StreetID: streetID}
	added := GeoObjectInput{Name: "Added", Group: testGroup, StreetID: streetID}

	want := map[string]GeoObjectInput{"same": same, "changed": changed, "added": added}
	remote := []GeoObject{
		{GeoObjectInput: same, ExternalID: new("same")},
		{Name: "Old name", Group: testGroup, StreetID: streetID, ExternalID: new("changed")},
		{GeoObjectInput: same, ExternalID: new("gone")},
		{GeoObjectInput: same},
	}

	p := diff(want, remote)

	upserts := slices.Sorted(maps.Keys(p.upserts))
	if !slices.Equal(upserts, []string{"added", "changed"}) {
		t.Errorf("upserts = %v, want [added changed]", upserts)
	}

	if !slices.Equal(p.deletes, []string{"gone"}) {
		t.Errorf("deletes = %v, want [gone]", p.deletes)
	}
}

func TestSkippedMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		skipped []string
		want    string
	}{
		{name: "none"},
		{name: "few", skipped: []string{"a", "b"}, want: "street not found on the address server: a, b"},
		{name: "many", skipped: []string{"a", "b", "c", "d", "e", "f", "g"}, want: "street not found on the address server: a, b, c, d, e and 2 more"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := skippedMessage(tt.skipped); got != tt.want {
				t.Errorf("skippedMessage = %q, want %q", got, tt.want)
			}
		})
	}
}
