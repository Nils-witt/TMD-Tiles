package webserver

import (
	"testing"

	"nilswitt.dev/tileserve-go/internal/store"
)

func TestNewTileBounds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		bounds store.MapVersionBounds
		want   tileBounds
	}{
		{
			name:   "whole world",
			bounds: store.MapVersionBounds{MinZoom: 0, MaxZoom: 4, West: -180, South: -85, East: 180, North: 85},
			want:   tileBounds{MinZoom: 0, MaxZoom: 4, West: -180, South: -85, East: 180, North: 85, CenterLng: 0, CenterLat: 0},
		},
		{
			name:   "regional extent",
			bounds: store.MapVersionBounds{MinZoom: 10, MaxZoom: 16, West: 6, South: 50, East: 8, North: 52},
			want:   tileBounds{MinZoom: 10, MaxZoom: 16, West: 6, South: 50, East: 8, North: 52, CenterLng: 7, CenterLat: 51},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := newTileBounds(tc.bounds); got != tc.want {
				t.Fatalf("newTileBounds(%+v) = %+v, want %+v", tc.bounds, got, tc.want)
			}
		})
	}
}
