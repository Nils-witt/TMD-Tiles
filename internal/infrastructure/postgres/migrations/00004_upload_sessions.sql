-- +goose Up
-- Resumable uploads of map versions. A session collects a zip in chunks under
-- <data-root>/uploads/<id>.part; only completing it creates the version.
-- expires_at is fixed at creation (24h): the sweeper deletes the row and the
-- part file after it, finished or not. locked_until is a lease held while a
-- chunk is written or the upload is completed, so neither two requests nor
-- the sweeper touch the part file at once.
CREATE TABLE upload_sessions (
    id uuid PRIMARY KEY,
    map_uuid uuid NOT NULL REFERENCES maps (uuid) ON DELETE CASCADE,
    created_by text NOT NULL,
    size bigint NOT NULL CHECK (size > 0),
    sha256 text NOT NULL,
    received bigint NOT NULL DEFAULT 0 CHECK (received >= 0 AND received <= size),
    state text NOT NULL DEFAULT 'uploading' CHECK (state IN ('uploading', 'finalizing')),
    locked_until timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);

CREATE INDEX idx_upload_sessions_expires_at ON upload_sessions (expires_at);
CREATE INDEX idx_upload_sessions_created_by ON upload_sessions (created_by);

-- +goose Down
-- The part files of open sessions stay behind; the sweeper of a version that
-- still knows the table would have removed them.
DROP TABLE upload_sessions;
