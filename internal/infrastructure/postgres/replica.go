package postgres

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5/stdlib"
	"nilswitt.dev/tmd-kit/replica"
	"nilswitt.dev/tmd-kit/tokens"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

// The replicated tables whose arrival a cache acts on, or that no client
// shows.
const (
	TableLogouts           = "provider_logouts"
	TableMapVersions       = "map_versions"
	TableMapArchives       = "map_version_archives"
	TableAuditLogs         = "audit_logs"
	TableSyncRemotes       = "sync_remotes"
	TableAddressSyncStates = "address_sync_states"
)

// ReplicaTables says for every table whether the read-only caches get it.
// Setup refuses a table that is in neither list, so a new one has to be put
// in one of them: a table with credentials, or with a state of this
// instance, into Local.
func ReplicaTables() replica.Tables {
	out := replica.Tables{
		// The audit entries about credentials stay with them.
		Replicated: []replica.Table{{
			Name: TableAuditLogs, OmitColumn: "entity_type",
			OmitValues: []string{domain.EntityAPIKey, domain.EntityAPIKeyScope, domain.EntityMCPToken, domain.EntityAPIToken},
		}},
		Local: []string{
			// An API key signs for one server's UUID, so it is of no use at
			// another.
			"api_keys", "api_key_scopes", "api_tokens", "mcp_tokens", "mcp_token_scopes",
			"upload_sessions", "goose_db_version", tokens.VersionTable,
		},
	}

	for _, name := range []string{
		"users", "groups", "group_members", "maps", "map_version_aliases", "map_version_layers",
		"map_permissions", "group_map_permissions", "geo_objects", "geo_object_groups", "geo_object_group_members", "sync_remote_maps",
		TableMapVersions, TableMapArchives, TableSyncRemotes, TableAddressSyncStates, TableLogouts,
	} {
		out.Replicated = append(out.Replicated, replica.Table{Name: name})
	}

	return out
}

// SchemaVersion returns the newest applied migration: instances exchange
// data only at the same one.
func (s *Store) SchemaVersion(ctx context.Context) (string, error) {
	db := stdlib.OpenDBFromPool(s.db)
	defer func() { _ = db.Close() }()

	provider, err := newMigrationProvider(db)
	if err != nil {
		return "", err
	}

	version, err := provider.GetDBVersion(ctx)
	if err != nil {
		return "", fmt.Errorf("read the migration version: %w", err)
	}

	return strconv.FormatInt(version, 10), nil
}

// ClearCaches forgets every row read before, as changes arrived that did not
// go through s.
func (s *Store) ClearCaches() {
	s.mapCache.clear()
	s.currentVersionCache.clear()
	s.permsCache.clear()
	s.commonNameCache.clear()
	s.mapPermCache.clear()
	s.mapAliasCache.clear()
	s.apiKeyCache.clear()
	s.apiKeyScopeCache.clear()
}
