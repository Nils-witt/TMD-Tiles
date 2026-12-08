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

// ErrNoTiles reports a missing version directory or one without z/x/y.png
// tiles.
var ErrNoTiles = errors.New("no tiles found")

// Bounds is a version's tile extent; the bounding box is derived from MaxZoom.
// Its fields match postgres.MapVersionBounds, so the two convert directly without
// a store dependency.
type Bounds struct {
	MinZoom int
	MaxZoom int
	West    float64
	South   float64
	East    float64
	North   float64
}

// ComputeBounds derives the bounding box from the highest zoom level: coarser
// tiles can span far more area than their data, inflating the box. It runs once
// per version at upload or sync time, and again only to backfill older
// versions.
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

// tileToLonLat returns a tile's north-west corner.
func tileToLonLat(x, y, z int) (lon, lat float64) {
	n := math.Pow(2, float64(z))
	lon = float64(x)/n*360.0 - 180.0
	latRad := math.Atan(math.Sinh(math.Pi * (1 - 2*float64(y)/n)))
	lat = latRad * 180.0 / math.Pi

	return lon, lat
}
