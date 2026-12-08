package addresssync

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// externalIDScheme starts every external ID this package writes.
const externalIDScheme = "tileserve:"

// ServerPrefix is the external ID prefix of every geo object this server
// pushes, so several tile server instances can share one address server.
func ServerPrefix(serverID uuid.UUID) string {
	return externalIDScheme + serverID.String() + ":"
}

// MapPrefix is the external ID prefix of the geo objects pushed for mapID.
func MapPrefix(serverID, mapID uuid.UUID) string {
	return ServerPrefix(serverID) + mapID.String() + ":"
}

// ExternalID identifies geo object objectID of mapID on the address server.
func ExternalID(serverID, mapID, objectID uuid.UUID) string {
	return MapPrefix(serverID, mapID) + objectID.String()
}

// mapIDFromExternalID returns the map an external ID written by serverID
// belongs to, or false if it isn't one.
func mapIDFromExternalID(serverID uuid.UUID, externalID string) (uuid.UUID, bool) {
	rest, ok := strings.CutPrefix(externalID, ServerPrefix(serverID))
	if !ok {
		return uuid.Nil, false
	}

	mapPart, _, ok := strings.Cut(rest, ":")
	if !ok {
		return uuid.Nil, false
	}

	id, err := uuid.Parse(mapPart)
	if err != nil {
		return uuid.Nil, false
	}

	return id, true
}

// parseHouseNumber splits "12a" into 12 and "a". It returns false for an
// empty house number or one that doesn't start with digits.
func parseHouseNumber(s string) (number int, addition string, ok bool) {
	s = strings.TrimSpace(s)

	end := strings.IndexFunc(s, func(r rune) bool { return !unicode.IsDigit(r) })
	if end < 0 {
		end = len(s)
	}

	number, err := strconv.Atoi(s[:end])
	if err != nil {
		return 0, "", false
	}

	return number, strings.TrimSpace(strings.TrimLeft(s[end:], " -/")), true
}

// selectStreet picks the street of obj from candidates found by name: its
// name must match in full and, when obj names a city or district, so must
// they, all case-insensitively. It returns false unless exactly one matches.
func selectStreet(obj postgres.GeoObjectRecord, candidates []Street) (Street, bool) {
	var (
		found Street
		count int
	)

	for _, c := range candidates {
		nameMatches := strings.EqualFold(strings.TrimSpace(obj.Street), c.Name)
		cityMatches := obj.City == "" || strings.EqualFold(strings.TrimSpace(obj.City), c.City)
		districtMatches := obj.CityDistrict == "" || strings.EqualFold(strings.TrimSpace(obj.CityDistrict), c.District)

		if nameMatches && cityMatches && districtMatches {
			found = c
			count++
		}
	}

	return found, count == 1
}

// selectHouseNumber picks the house number with addition from candidates,
// which all share one number. Additions compare case-insensitively.
func selectHouseNumber(addition string, candidates []HouseNumber) (HouseNumber, bool) {
	for _, c := range candidates {
		var candidateAddition string
		if c.NumberAddition != nil {
			candidateAddition = *c.NumberAddition
		}

		if strings.EqualFold(strings.TrimSpace(candidateAddition), addition) {
			return c, true
		}
	}

	return HouseNumber{}, false
}

// toInput is the address server's version of obj, grouped under the map's
// name.
func toInput(obj postgres.GeoObjectRecord, mapName string, streetID uuid.UUID, houseNumberID *uuid.UUID) GeoObjectInput {
	name := obj.Name
	if name == "" {
		name = obj.UUID.String()
	}

	return GeoObjectInput{
		Name:          name,
		Group:         mapName,
		StreetID:      streetID,
		HouseNumberID: houseNumberID,
		Latitude:      obj.Latitude,
		Longitude:     obj.Longitude,
	}
}

// sameInput reports whether remote already holds want.
func sameInput(want, remote GeoObjectInput) bool {
	sameHouseNumber := (want.HouseNumberID == nil) == (remote.HouseNumberID == nil) &&
		(want.HouseNumberID == nil || *want.HouseNumberID == *remote.HouseNumberID)

	return want.Name == remote.Name &&
		want.Group == remote.Group &&
		want.StreetID == remote.StreetID &&
		sameHouseNumber &&
		want.Latitude == remote.Latitude &&
		want.Longitude == remote.Longitude
}

// plan is the work that brings the address server in line with a map.
type plan struct {
	upserts map[string]GeoObjectInput
	deletes []string
}

// diff plans the upserts and deletes that turn remote into want, both keyed
// by external ID. Remote objects without an external ID are ignored.
func diff(want map[string]GeoObjectInput, remote []GeoObject) plan {
	p := plan{upserts: map[string]GeoObjectInput{}, deletes: []string{}}
	remoteByID := make(map[string]GeoObjectInput, len(remote))

	for _, r := range remote {
		if r.ExternalID == nil {
			continue
		}

		remoteByID[*r.ExternalID] = r.GeoObjectInput
		if _, ok := want[*r.ExternalID]; !ok {
			p.deletes = append(p.deletes, *r.ExternalID)
		}
	}

	for id, in := range want {
		if r, ok := remoteByID[id]; !ok || !sameInput(in, r) {
			p.upserts[id] = in
		}
	}

	return p
}
