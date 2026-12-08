package sync

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/events"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// syncMapLayers always runs, unlike geo objects. A remote predating layers
// (404) is skipped.
func (s *remoteSyncer) syncMapLayers(ctx context.Context, mapID uuid.UUID, remoteVersions []postgres.MapVersionRecord) error {
	for _, v := range remoteVersions {
		err := s.syncLayersForVersion(ctx, mapID, v.Version)
		if isNotFound(err) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("sync layers for version %s: %w", v.Version, err)
		}
	}

	return nil
}

func isNotFound(err error) bool {
	statusErr, ok := errors.AsType[*StatusError](err)

	return ok && statusErr.Status == http.StatusNotFound
}

// syncLayersForVersion only fetches data for new or changed layers.
func (s *remoteSyncer) syncLayersForVersion(ctx context.Context, mapID uuid.UUID, version string) error {
	remoteLayers, err := s.client.ListMapLayers(ctx, mapID, version)
	if err != nil {
		return fmt.Errorf("list remote layers: %w", err)
	}

	localLayers, err := s.st.ListMapLayers(ctx, mapID, version)
	if err != nil {
		return fmt.Errorf("list local layers: %w", err)
	}

	toUpsert, toDelete := reconcileLayers(localLayers, remoteLayers)
	if len(toUpsert) > 0 || len(toDelete) > 0 {
		s.logf("sync map %s: upserting %d layer(s), deleting %d layer(s) for version %s", mapID, len(toUpsert), len(toDelete), version)
	}

	// One notice per version, even if a later layer fails.
	if len(toUpsert) > 0 || len(toDelete) > 0 {
		defer publishSynced(s.st, events.EntityMapVersionLayer, mapID, version)
	}

	for _, info := range toUpsert {
		if err := s.pullLayer(ctx, mapID, version, info); err != nil {
			return err
		}
	}

	for _, name := range toDelete {
		if err := s.st.DeleteMapLayer(ctx, mapID, version, name); err != nil && !errors.Is(err, postgres.ErrMapLayerNotFound) {
			return fmt.Errorf("delete layer %q: %w", name, err)
		}
	}

	return nil
}

// pullLayer skips a layer that vanished on the remote since it was listed; the
// next sync sees it gone.
func (s *remoteSyncer) pullLayer(ctx context.Context, mapID uuid.UUID, version string, info postgres.MapLayerInfo) error {
	data, err := s.client.GetMapLayer(ctx, mapID, version, info.Name)
	if isNotFound(err) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("fetch layer %q: %w", info.Name, err)
	}

	if err := s.st.UpsertSyncedMapLayer(ctx, mapID, version, postgres.MapLayerRecord{MapLayerInfo: info, Data: data}); err != nil {
		return fmt.Errorf("upsert layer %q: %w", info.Name, err)
	}

	return nil
}

// reconcileLayers returns layers to upsert (new, or UpdatedAt differs) and
// names to delete, ignoring remote layers with invalid names.
//
//nolint:dupl // structurally the same as reconcileGeoObjectGroups; see that function's nolint for why
func reconcileLayers(local, remote []postgres.MapLayerInfo) (toUpsert []postgres.MapLayerInfo, toDelete []string) {
	localByName := make(map[string]postgres.MapLayerInfo, len(local))
	for _, l := range local {
		localByName[l.Name] = l
	}

	remoteNames := make(map[string]bool, len(remote))

	for _, r := range remote {
		if !postgres.ValidLayerName(r.Name) {
			continue
		}

		remoteNames[r.Name] = true

		if l, ok := localByName[r.Name]; !ok || !l.UpdatedAt.Equal(r.UpdatedAt) {
			toUpsert = append(toUpsert, r)
		}
	}

	for _, l := range local {
		if !remoteNames[l.Name] {
			toDelete = append(toDelete, l.Name)
		}
	}

	return toUpsert, toDelete
}
