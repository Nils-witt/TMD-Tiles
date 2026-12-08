package postgres

import (
	"nilswitt.dev/tmd-tiles/internal/usecase/access"
	"nilswitt.dev/tmd-tiles/internal/usecase/mapdata"
)

// The use cases' ports Store implements, checked here because the use cases
// may not import this package.
var (
	_ access.Store           = (*Store)(nil)
	_ mapdata.MapDeleter     = (*Store)(nil)
	_ mapdata.VersionDeleter = (*Store)(nil)
)
