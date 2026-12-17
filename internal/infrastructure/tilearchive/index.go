package tilearchive

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/sync/errgroup"
)

// tileIndexBackfillConcurrency bounds open file descriptors for a data root
// with many maps.
const tileIndexBackfillConcurrency = 8

// tileIndex lets a client enumerate a version's tiles without probing
// coordinates blindly.
type tileIndex struct {
	Tiles []tileCoord `json:"tiles"`
}

type tileCoord struct {
	Z int `json:"z"`
	X int `json:"x"`
	Y int `json:"y"`
}

// WriteTileIndex writes destDir's index.json, sorted by z, x, y.
func WriteTileIndex(destDir string) error {
	tiles, err := scanTileCoords(destDir)
	if err != nil {
		return err
	}

	sort.Slice(tiles, func(i, j int) bool {
		if tiles[i].Z != tiles[j].Z {
			return tiles[i].Z < tiles[j].Z
		}

		if tiles[i].X != tiles[j].X {
			return tiles[i].X < tiles[j].X
		}

		return tiles[i].Y < tiles[j].Y
	})

	data, err := json.Marshal(tileIndex{Tiles: tiles})
	if err != nil {
		return fmt.Errorf("marshal tile index: %w", err)
	}

	if err := os.WriteFile(filepath.Join(destDir, "index.json"), data, 0o600); err != nil {
		return fmt.Errorf("write tile index: %w", err)
	}

	return nil
}

func scanTileCoords(destDir string) ([]tileCoord, error) {
	zEntries, err := os.ReadDir(destDir)
	if err != nil {
		return nil, fmt.Errorf("read version dir: %w", err)
	}

	var tiles []tileCoord

	for _, ze := range zEntries {
		if !ze.IsDir() {
			continue
		}

		z, err := strconv.Atoi(ze.Name())
		if err != nil {
			continue
		}

		zTiles, err := scanZoomTiles(destDir, ze.Name(), z)
		if err != nil {
			return nil, err
		}

		tiles = append(tiles, zTiles...)
	}

	return tiles, nil
}

func scanZoomTiles(destDir, zName string, z int) ([]tileCoord, error) {
	xEntries, err := os.ReadDir(filepath.Join(destDir, zName))
	if err != nil {
		return nil, fmt.Errorf("read zoom dir %s: %w", zName, err)
	}

	var tiles []tileCoord

	for _, xe := range xEntries {
		if !xe.IsDir() {
			continue
		}

		x, err := strconv.Atoi(xe.Name())
		if err != nil {
			continue
		}

		yEntries, err := os.ReadDir(filepath.Join(destDir, zName, xe.Name()))
		if err != nil {
			return nil, fmt.Errorf("read x dir %s/%s: %w", zName, xe.Name(), err)
		}

		for _, ye := range yEntries {
			y, err := strconv.Atoi(strings.TrimSuffix(ye.Name(), ".png"))
			if err != nil || !numericPNGRE.MatchString(ye.Name()) {
				continue
			}

			tiles = append(tiles, tileCoord{Z: z, X: x, Y: y})
		}
	}

	return tiles, nil
}

// EnsureTileIndexes backfills a missing index.json and archive for every
// version under dataRoot, so versions stored before they existed, or whose
// write failed, need no re-upload. It runs once at startup, maps concurrently,
// and also applies perms to ArchivesDir and existing archives.
func EnsureTileIndexes(dataRoot string, perms ArchivePerms) error {
	overlays, err := os.ReadDir(dataRoot)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read data root: %w", err)
	}

	if err := EnsureArchivesDir(dataRoot, perms.Dir); err != nil {
		return err
	}

	g := new(errgroup.Group)
	g.SetLimit(tileIndexBackfillConcurrency)

	for _, overlay := range overlays {
		if !overlay.IsDir() || overlay.Name() == archivesDirName || overlay.Name() == uploadsDirName {
			continue
		}

		overlayName := overlay.Name()

		g.Go(func() error {
			return ensureOverlayTileIndexes(dataRoot, overlayName, perms.File)
		})
	}

	return g.Wait()
}

func ensureOverlayTileIndexes(dataRoot, overlayName string, archiveMode fs.FileMode) error {
	overlayDir := filepath.Join(dataRoot, overlayName)

	versions, err := os.ReadDir(overlayDir)
	if err != nil {
		return fmt.Errorf("read overlay dir %s: %w", overlayName, err)
	}

	for _, version := range versions {
		// Skip in-progress uploads' ".upload-*" staging directories.
		if !version.IsDir() || !NumericSegmentRE.MatchString(version.Name()) {
			continue
		}

		versionDir := filepath.Join(overlayDir, version.Name())

		if err := ensureTileIndex(versionDir); err != nil {
			return fmt.Errorf("tile index for %s/%s: %w", overlayName, version.Name(), err)
		}

		// After the index, since the archive includes it.
		if err := ensureVersionArchive(versionDir, versionArchivePath(dataRoot, overlayName, version.Name()), archiveMode); err != nil {
			return fmt.Errorf("version archive for %s/%s: %w", overlayName, version.Name(), err)
		}
	}

	return nil
}

func ensureTileIndex(versionDir string) error {
	_, err := os.Stat(filepath.Join(versionDir, "index.json"))
	if err == nil {
		return nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat index.json: %w", err)
	}

	slog.Info("backfilling missing tile index", "path", versionDir)

	return WriteTileIndex(versionDir)
}
