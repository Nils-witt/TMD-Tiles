-- +goose Up
-- The digest of each version's archive (<data-root>/archives), by which the
-- read-only caches get it. The cloud fills it in the background
-- (tilereplica.Recorder). size and modified_at are the file's when it was
-- hashed: a rebuilt archive differs in them and is hashed again.
CREATE TABLE map_version_archives (
    map_uuid uuid NOT NULL,
    version text NOT NULL,
    sha256 text NOT NULL CHECK (length(sha256) = 64),
    size bigint NOT NULL,
    modified_at timestamptz NOT NULL,
    PRIMARY KEY (map_uuid, version),
    FOREIGN KEY (map_uuid, version) REFERENCES map_versions (map_uuid, version) ON DELETE CASCADE
);

CREATE INDEX idx_map_version_archives_sha256 ON map_version_archives (sha256);

-- +goose Down
DROP TABLE map_version_archives;
