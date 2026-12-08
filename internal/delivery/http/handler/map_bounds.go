package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
	"nilswitt.dev/tmd-tiles/internal/domain"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
)

// tileBounds' center and MinZoom make a map preview's initial view: MinZoom is
// a level that actually has tiles.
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

func newTileBounds(b domain.MapVersionBounds) tileBounds {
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

// MapVersionBoundsHandler serves GET /maps/{id}/version/{version}/bounds.
func MapVersionBoundsHandler(st *postgres.Store, dataRoot string) http.HandlerFunc {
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
		if errors.Is(err, domain.ErrMapVersionNotFound) {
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

// EnsureMapVersionBounds computes and stores missing bounds from disk, so each
// version is scanned at most once. It returns domain.ErrMapVersionNotFound or
// tilearchive.ErrNoTiles.
func EnsureMapVersionBounds(ctx context.Context, st *postgres.Store, dataRoot string, id uuid.UUID, version string) (*domain.MapVersionBounds, error) {
	bounds, err := st.GetMapVersionBounds(ctx, id, version)
	if err != nil || bounds != nil {
		return bounds, err
	}

	b, err := tilearchive.ComputeBounds(tilearchive.MapVersionDir(dataRoot, id, version))
	if err != nil {
		return nil, err
	}

	computed := (*domain.MapVersionBounds)(b)

	// Failing to store only means the next request scans disk again.
	if err := st.SetMapVersionBounds(ctx, id, version, *computed); err != nil {
		slog.Error("failed to store map version bounds", "map_id", id, "version", version, "error", err)
	}

	return computed, nil
}

// BackfillMapVersionBounds computes missing bounds once in the background at
// startup. Versions without tiles are retried next startup, and other failures
// are logged so one version doesn't block the rest.
func BackfillMapVersionBounds(ctx context.Context, st *postgres.Store, dataRoot string) error {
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
			slog.Error("failed to backfill map version bounds", "map_id", ref.MapUUID, "version", ref.Version, "error", err)
			continue
		}

		err = st.SetMapVersionBounds(ctx, ref.MapUUID, ref.Version, domain.MapVersionBounds(*b))
		if err != nil && !errors.Is(err, domain.ErrMapVersionNotFound) {
			slog.Error("failed to backfill map version bounds", "map_id", ref.MapUUID, "version", ref.Version, "error", err)
		}
	}

	return nil
}
