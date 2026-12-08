package postgres

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

func TestMapVersionBoundsValueScanRoundTrip(t *testing.T) {
	t.Parallel()

	want := domain.MapVersionBounds{MinZoom: 3, MaxZoom: 17, West: -10.5, South: 40.25, East: 12.125, North: 55}

	tests := []struct {
		name string
		wrap func(string) any
	}{
		{name: "string source", wrap: func(s string) any { return s }},
		{name: "bytes source", wrap: func(s string) any { return []byte(s) }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			v, err := want.Value()
			if err != nil {
				t.Fatalf("Value: %v", err)
			}

			str, ok := v.(string)
			if !ok {
				t.Fatalf("Value returned %T, want string", v)
			}

			var got domain.MapVersionBounds
			if err := got.Scan(tc.wrap(str)); err != nil {
				t.Fatalf("Scan: %v", err)
			}

			if got != want {
				t.Fatalf("round trip = %+v, want %+v", got, want)
			}
		})
	}
}

func TestMapVersionBoundsScanRejectsUnsupportedType(t *testing.T) {
	t.Parallel()

	var b domain.MapVersionBounds
	if err := b.Scan(42); err == nil {
		t.Fatal("Scan(42) succeeded, want an error")
	}
}

// mustCreateVersionsWithAndWithoutBounds returns the map and its uploaded
// version; its synced version "100" has no bounds.
func mustCreateVersionsWithAndWithoutBounds(t *testing.T, s *Store, uploaded *domain.MapVersionBounds) (uuid.UUID, string) {
	t.Helper()

	ctx := context.Background()
	mapID := mustCreateMap(t, s, mustCreateUser(t, s, domain.Permissions{}))

	m, err := s.IncrementMapVersion(ctx, mapID, "test", uploaded)
	if err != nil {
		t.Fatalf("IncrementMapVersion: %v", err)
	}

	if err := s.RecordSyncedMapVersion(ctx, mapID, "100", "remote", time.Now(), nil); err != nil {
		t.Fatalf("RecordSyncedMapVersion: %v", err)
	}

	return mapID, m.CurrentVersion
}

func TestGetMapVersionBounds(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	uploaded := &domain.MapVersionBounds{MinZoom: 2, MaxZoom: 9, West: -20, South: 10, East: 30, North: 50}
	mapID, uploadedVersion := mustCreateVersionsWithAndWithoutBounds(t, s, uploaded)

	tests := []struct {
		name    string
		version string
		want    *domain.MapVersionBounds
		wantErr error
	}{
		{name: "bounds stored at insert", version: uploadedVersion, want: uploaded},
		{name: "no bounds yet", version: "100", want: nil},
		{name: "unknown version", version: "999", wantErr: domain.ErrMapVersionNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := s.GetMapVersionBounds(context.Background(), mapID, tc.version)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}

			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("bounds = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestListMapVersionsWithoutBounds(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	mapID, uploadedVersion := mustCreateVersionsWithAndWithoutBounds(t, s, &domain.MapVersionBounds{MinZoom: 1, MaxZoom: 2})

	missing, err := s.ListMapVersionsWithoutBounds(context.Background())
	if err != nil {
		t.Fatalf("ListMapVersionsWithoutBounds: %v", err)
	}

	if !slices.Contains(missing, domain.MapVersionRef{MapUUID: mapID, Version: "100"}) {
		t.Errorf("missing version 100 in %+v", missing)
	}

	if slices.Contains(missing, domain.MapVersionRef{MapUUID: mapID, Version: uploadedVersion}) {
		t.Errorf("version %s has bounds but was listed", uploadedVersion)
	}
}

func TestSetMapVersionBounds(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	ctx := context.Background()
	uploaded := domain.MapVersionBounds{MinZoom: 2, MaxZoom: 9, West: -20, South: 10, East: 30, North: 50}
	mapID, uploadedVersion := mustCreateVersionsWithAndWithoutBounds(t, s, &uploaded)

	backfilled := domain.MapVersionBounds{MinZoom: 5, MaxZoom: 5, West: 1, South: 2, East: 3, North: 4}
	if err := s.SetMapVersionBounds(ctx, mapID, "100", backfilled); err != nil {
		t.Fatalf("SetMapVersionBounds: %v", err)
	}

	if err := s.SetMapVersionBounds(ctx, mapID, "999", backfilled); !errors.Is(err, domain.ErrMapVersionNotFound) {
		t.Fatalf("SetMapVersionBounds(unknown) err = %v, want ErrMapVersionNotFound", err)
	}

	versions, err := s.ListMapVersions(ctx, mapID)
	if err != nil {
		t.Fatalf("ListMapVersions: %v", err)
	}

	want := map[string]domain.MapVersionBounds{uploadedVersion: uploaded, "100": backfilled}
	for _, v := range versions {
		if v.Bounds == nil || *v.Bounds != want[v.Version] {
			t.Errorf("ListMapVersions version %s bounds = %+v, want %+v", v.Version, v.Bounds, want[v.Version])
		}
	}
}
