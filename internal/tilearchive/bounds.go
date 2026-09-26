package tilearchive

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ErrNoTiles is returned by ComputeBounds when a version directory is
// missing or holds no z/x/y.png tiles.
var ErrNoTiles = errors.New("no tiles found")

// Bounds describes the real-world extent of a version's tile pyramid. MinZoom
// is the lowest zoom level that actually has tiles, MaxZoom the highest (and
// the one the bounding box is derived from). Its field set deliberately
// matches store.MapVersionBounds so callers can convert between the two
// directly, keeping this package free of any store dependency.
type Bounds struct {
	MinZoom int
	MaxZoom int
	West    float64
	South   float64
	East    float64
	North   float64
}

// ComputeBounds scans versionDir's zoom directories (top-level, numeric) to
// find the min and max zoom present, then unions the x/y extent of every
// tile at the maximum zoom into a lon/lat bounding box. The maximum zoom is
// used (rather than the minimum) because tiles at lower zoom levels are so
// coarse that a single one can span far more area than the data it holds,
// inflating the box; the finest level's tiles hug the real coverage most
// tightly, at the cost of scanning the most tiles.
//
// It's run once per version, on the freshly extracted staging directory at
// upload or sync time, and the result is stored alongside the version; it
// only needs to scan disk again to backfill versions stored before bounds
// were recorded.
func ComputeBounds(versionDir string) (*Bounds, error) {
	entries, err := os.ReadDir(versionDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoTiles
	}

	if err != nil {
		return nil, fmt.Errorf("read version dir: %w", err)
	}

	var zooms []int

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}

		z, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}

		zooms = append(zooms, z)
	}

	if len(zooms) == 0 {
		return nil, ErrNoTiles
	}

	sort.Ints(zooms)
	minZoom, maxZoom := zooms[0], zooms[len(zooms)-1]

	minX, minY, maxX, maxY, err := tileExtentAtZoom(versionDir, maxZoom)
	if err != nil {
		return nil, err
	}

	west, north := tileToLonLat(minX, minY, maxZoom)
	east, south := tileToLonLat(maxX+1, maxY+1, maxZoom)

	return &Bounds{
		MinZoom: minZoom,
		MaxZoom: maxZoom,
		West:    west,
		South:   south,
		East:    east,
		North:   north,
	}, nil
}

// tileExtentAtZoom returns the min/max x and y tile coordinates found under
// versionDir/<z>/.
func tileExtentAtZoom(versionDir string, z int) (minX, minY, maxX, maxY int, err error) {
	zoomDir := filepath.Join(versionDir, strconv.Itoa(z))

	xEntries, err := os.ReadDir(zoomDir)
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("read zoom dir: %w", err)
	}

	found := false

	for _, xe := range xEntries {
		if !xe.IsDir() {
			continue
		}

		x, err := strconv.Atoi(xe.Name())
		if err != nil {
			continue
		}

		yEntries, err := os.ReadDir(filepath.Join(zoomDir, xe.Name()))
		if err != nil {
			continue
		}

		for _, ye := range yEntries {
			y, err := strconv.Atoi(strings.TrimSuffix(ye.Name(), ".png"))
			if err != nil || !strings.HasSuffix(ye.Name(), ".png") {
				continue
			}

			if !found {
				minX, maxX, minY, maxY = x, x, y, y
				found = true

				continue
			}

			minX, maxX = min(minX, x), max(maxX, x)
			minY, maxY = min(minY, y), max(maxY, y)
		}
	}

	if !found {
		return 0, 0, 0, 0, ErrNoTiles
	}

	return minX, minY, maxX, maxY, nil
}

// tileToLonLat returns the lon/lat of a tile coordinate's top-left (north-west) corner.
func tileToLonLat(x, y, z int) (lon, lat float64) {
	n := math.Pow(2, float64(z))
	lon = float64(x)/n*360.0 - 180.0
	latRad := math.Atan(math.Sinh(math.Pi * (1 - 2*float64(y)/n)))
	lat = latRad * 180.0 / math.Pi

	return lon, lat
}
