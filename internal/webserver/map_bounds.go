package webserver

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/google/uuid"
	"nilswitt.dev/tileserve-go/internal/httputil"

	"nilswitt.dev/tileserve-go/internal/store"
	"nilswitt.dev/tileserve-go/internal/tilearchive"
)

// tileBounds is the response body of the bounds route: a version's stored
// store.MapVersionBounds plus its center. CenterLng/CenterLat and MinZoom are
// meant to be used directly as a map preview's initial view: MinZoom is
// guaranteed to be a zoom level that actually has tiles, unlike an arbitrary
// computed zoom that might fall between levels.
type tileBounds struct {
	MinZoom   int     `json:"minZoom"`
	MaxZoom   int     `json:"maxZoom"`
	West      float64 `json:"west"`
	South     float64 `json:"south"`
	East      float64 `json:"east"`
	North     float64 `json:"north"`
	CenterLng float64 `json:"centerLng"`
	CenterLat float64 `json:"centerLat"`
}

func newTileBounds(b store.MapVersionBounds) tileBounds {
	return tileBounds{
		MinZoom:   b.MinZoom,
		MaxZoom:   b.MaxZoom,
		West:      b.West,
		South:     b.South,
		East:      b.East,
		North:     b.North,
		CenterLng: (b.West + b.East) / 2,
		CenterLat: (b.South + b.North) / 2,
	}
}

// MapVersionBoundsHandler serves GET /maps/{id}/version/{version}/bounds:
// the tile extent of a map version, gated the same way as archive/geo-objects
// (getViewableMap).
func MapVersionBoundsHandler(st *store.Store, dataRoot string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if _, ok := getViewableMap(w, r, st, id); !ok {
			return
		}

		version, ok := resolveVersionSegment(w, r, st, id, r.PathValue("version"))
		if !ok {
			return
		}

		if !tilearchive.NumericSegmentRE.MatchString(version) {
			http.Error(w, "invalid version", http.StatusBadRequest)
			return
		}

		bounds, err := EnsureMapVersionBounds(r.Context(), st, dataRoot, id, version)
		if errors.Is(err, store.ErrMapVersionNotFound) {
			http.Error(w, "version not found", http.StatusNotFound)
			return
		}

		if err != nil {
			writeStoreError(w, err, tilearchive.ErrNoTiles, http.StatusNotFound, "no tiles found for this version", "failed to get bounds")
			return
		}

		httputil.WriteJSON(w, http.StatusOK, newTileBounds(*bounds))
	}
}

// EnsureMapVersionBounds returns the stored bounds of a map version. For a
// version recorded before bounds were stored, it computes them from the
// version's tiles on disk and stores the result, so each version's disk
// scan happens at most once. It returns store.ErrMapVersionNotFound for an
// unknown version and tilearchive.ErrNoTiles if the version has no tiles.
func EnsureMapVersionBounds(ctx context.Context, st *store.Store, dataRoot string, id uuid.UUID, version string) (*store.MapVersionBounds, error) {
	bounds, err := st.GetMapVersionBounds(ctx, id, version)
	if err != nil || bounds != nil {
		return bounds, err
	}

	b, err := tilearchive.ComputeBounds(tilearchive.MapVersionDir(dataRoot, id, version))
	if err != nil {
		return nil, err
	}

	computed := (*store.MapVersionBounds)(b)

	// Failing to store only means the next request scans disk again.
	if err := st.SetMapVersionBounds(ctx, id, version, *computed); err != nil {
		log.Printf("store bounds for map %s version %s: %v", id, version, err)
	}

	return computed, nil
}

// BackfillMapVersionBounds computes and stores the bounds of every map
// version that doesn't have them yet, i.e. versions recorded before bounds
// were stored. It's meant to run once in the background at startup, so
// version listings carry bounds without waiting for each version's bounds
// route to be hit. Versions without tiles on disk are skipped (and retried
// on the next startup); any other per-version failure is logged and skipped
// so one bad version doesn't block the rest.
func BackfillMapVersionBounds(ctx context.Context, st *store.Store, dataRoot string) error {
	refs, err := st.ListMapVersionsWithoutBounds(ctx)
	if err != nil {
		return err
	}

	for _, ref := range refs {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		b, err := tilearchive.ComputeBounds(tilearchive.MapVersionDir(dataRoot, ref.MapUUID, ref.Version))
		if errors.Is(err, tilearchive.ErrNoTiles) {
			continue
		}

		if err != nil {
			log.Printf("backfill bounds for map %s version %s: %v", ref.MapUUID, ref.Version, err)
			continue
		}

		err = st.SetMapVersionBounds(ctx, ref.MapUUID, ref.Version, store.MapVersionBounds(*b))
		if err != nil && !errors.Is(err, store.ErrMapVersionNotFound) {
			log.Printf("backfill bounds for map %s version %s: %v", ref.MapUUID, ref.Version, err)
		}
	}

	return nil
}
