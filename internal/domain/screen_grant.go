package domain

import (
	"errors"
	"slices"

	"github.com/google/uuid"
)

// ErrScreenTokenRejected is wrapped by the errors of a screen's token that is
// not accepted, unlike those of a check that failed.
var ErrScreenTokenRejected = errors.New("screen token rejected")

// ScreenGrant is what a screen's token lets it read: the maps an operator
// sent it.
type ScreenGrant struct {
	Maps []uuid.UUID
}

// MapAllowed reports whether the screen may read mapID, if the operator may.
func (g ScreenGrant) MapAllowed(mapID uuid.UUID) bool {
	return slices.Contains(g.Maps, mapID)
}
