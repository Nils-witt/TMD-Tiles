package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

const uploadSessionColumns = `id, map_uuid, created_by, size, sha256, received, created_at, expires_at`

// The lease conditions every claim shares: the session isn't expired and no
// other request holds it. An expired lease is free, so a request that died
// mid-write can't block its session.
const uploadSessionClaimable = `expires_at > now() AND (locked_until IS NULL OR locked_until <= now())`

// CreateUploadSession returns ErrMapNotFound or ErrUploadSessionLimit. The
// creator's advisory lock keeps two concurrent creates from both passing the
// limit.
func (s *Store) CreateUploadSession(ctx context.Context, n domain.NewUploadSession) (domain.UploadSession, error) {
	var session domain.UploadSession

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('upload_sessions:' || $1, 0))`, n.CreatedBy); err != nil {
			return fmt.Errorf("lock upload sessions: %w", err)
		}

		var open int

		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM upload_sessions WHERE created_by = $1 AND expires_at > now()
		`, n.CreatedBy).Scan(&open); err != nil {
			return fmt.Errorf("count upload sessions: %w", err)
		}

		if open >= n.MaxOpen {
			return domain.ErrUploadSessionLimit
		}

		var err error

		session, err = queryOne[domain.UploadSession](ctx, tx, `
			INSERT INTO upload_sessions (id, map_uuid, created_by, size, sha256, expires_at)
			VALUES ($1, $2, $3, $4, $5, now() + $6 * interval '1 second')
			RETURNING `+uploadSessionColumns,
			uuid.New(), n.MapID, n.CreatedBy, n.Size, n.SHA256, int64(n.TTL.Seconds()))
		if isPgErrCode(err, "23503") {
			return domain.ErrMapNotFound
		}

		if err != nil {
			return fmt.Errorf("insert upload session: %w", err)
		}

		return nil
	})
	if err != nil {
		return domain.UploadSession{}, err
	}

	return session, nil
}

// GetUploadSession returns the session id of map mapID that createdBy
// started, ErrUploadSessionNotFound, or ErrUploadSessionExpired.
func (s *Store) GetUploadSession(ctx context.Context, mapID, id uuid.UUID, createdBy string) (domain.UploadSession, error) {
	st, err := s.uploadSessionState(ctx, mapID, id, createdBy)
	if err != nil {
		return domain.UploadSession{}, err
	}

	if st.expired {
		return domain.UploadSession{}, domain.ErrUploadSessionExpired
	}

	return st.UploadSession, nil
}

// ClaimUploadChunk leases the session for writing a chunk at offset, for at
// most lease. Release it with FinishUploadChunk or ReleaseUploadSession. It
// returns ErrUploadSessionNotFound, ErrUploadSessionExpired,
// ErrUploadSessionBusy or ErrUploadOffsetMismatch, the last two with the
// session as it is.
func (s *Store) ClaimUploadChunk(ctx context.Context, mapID, id uuid.UUID, createdBy string, offset int64, lease time.Duration) (domain.UploadSession, error) {
	session, err := queryOne[domain.UploadSession](ctx, s.db, `
		UPDATE upload_sessions SET locked_until = now() + $5 * interval '1 second'
		WHERE id = $1 AND map_uuid = $2 AND created_by = $3 AND state = 'uploading' AND received = $4
			AND `+uploadSessionClaimable+`
		RETURNING `+uploadSessionColumns,
		id, mapID, createdBy, offset, int64(lease.Seconds()))

	return s.explainClaim(ctx, mapID, id, createdBy, session, err, domain.ErrUploadOffsetMismatch)
}

// ClaimUploadCompletion leases a fully received session for completing it,
// and marks it finalizing: later claims fail with ErrUploadSessionBusy even
// after the lease, until ReleaseUploadSession, so a version is never created
// twice. It returns the errors of ClaimUploadChunk, with ErrUploadIncomplete
// in place of ErrUploadOffsetMismatch.
func (s *Store) ClaimUploadCompletion(ctx context.Context, mapID, id uuid.UUID, createdBy string, lease time.Duration) (domain.UploadSession, error) {
	session, err := queryOne[domain.UploadSession](ctx, s.db, `
		UPDATE upload_sessions SET state = 'finalizing', locked_until = now() + $4 * interval '1 second'
		WHERE id = $1 AND map_uuid = $2 AND created_by = $3 AND state = 'uploading' AND received = size
			AND `+uploadSessionClaimable+`
		RETURNING `+uploadSessionColumns,
		id, mapID, createdBy, int64(lease.Seconds()))

	return s.explainClaim(ctx, mapID, id, createdBy, session, err, domain.ErrUploadIncomplete)
}

// explainClaim passes a claim's result through, or works out why it updated
// no row: condErr is the answer when the session is otherwise claimable.
func (s *Store) explainClaim(
	ctx context.Context, mapID, id uuid.UUID, createdBy string, session domain.UploadSession, err, condErr error,
) (domain.UploadSession, error) {
	if err == nil {
		return session, nil
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		return domain.UploadSession{}, fmt.Errorf("claim upload session: %w", err)
	}

	row, err := s.uploadSessionState(ctx, mapID, id, createdBy)
	if err != nil {
		return domain.UploadSession{}, err
	}

	switch {
	case row.expired:
		return domain.UploadSession{}, domain.ErrUploadSessionExpired
	case row.busy:
		return row.UploadSession, domain.ErrUploadSessionBusy
	default:
		return row.UploadSession, condErr
	}
}

// FinishUploadChunk records that the session's part file now holds received
// bytes, and releases the lease.
func (s *Store) FinishUploadChunk(ctx context.Context, id uuid.UUID, received int64) error {
	if _, err := s.db.Exec(ctx, `
		UPDATE upload_sessions SET received = $2, locked_until = NULL WHERE id = $1
	`, id, received); err != nil {
		return fmt.Errorf("record upload chunk: %w", err)
	}

	return nil
}

// ReleaseUploadSession frees a session claimed by ClaimUploadChunk or
// ClaimUploadCompletion without changing its data, so the client can retry.
func (s *Store) ReleaseUploadSession(ctx context.Context, id uuid.UUID) error {
	if _, err := s.db.Exec(ctx, `
		UPDATE upload_sessions SET locked_until = NULL, state = 'uploading' WHERE id = $1
	`, id); err != nil {
		return fmt.Errorf("release upload session: %w", err)
	}

	return nil
}

// AbortUploadSession deletes a session its creator gives up on. It returns
// ErrUploadSessionNotFound, or ErrUploadSessionBusy while a request holds it.
func (s *Store) AbortUploadSession(ctx context.Context, mapID, id uuid.UUID, createdBy string) error {
	tag, err := s.db.Exec(ctx, `
		DELETE FROM upload_sessions
		WHERE id = $1 AND map_uuid = $2 AND created_by = $3 AND state = 'uploading'
			AND (locked_until IS NULL OR locked_until <= now())
	`, id, mapID, createdBy)
	if err != nil {
		return fmt.Errorf("delete upload session: %w", err)
	}

	if tag.RowsAffected() > 0 {
		return nil
	}

	if _, err := s.uploadSessionState(ctx, mapID, id, createdBy); err != nil {
		return err
	}

	return domain.ErrUploadSessionBusy
}

// DeleteUploadSession deletes a session whatever its state, once the server
// is done with it.
func (s *Store) DeleteUploadSession(ctx context.Context, id uuid.UUID) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM upload_sessions WHERE id = $1`, id); err != nil {
		return fmt.Errorf("delete upload session: %w", err)
	}

	return nil
}

// DeleteExpiredUploadSessions deletes the sessions past their expiry that no
// request holds, and returns their ids so their part files can go too. A
// completion still running at expiry keeps its session until its lease ends.
func (s *Store) DeleteExpiredUploadSessions(ctx context.Context) ([]uuid.UUID, error) {
	ids, err := queryColumn[uuid.UUID](ctx, s.db, `
		DELETE FROM upload_sessions
		WHERE expires_at <= now() AND (locked_until IS NULL OR locked_until <= now())
		RETURNING id
	`)
	if err != nil {
		return nil, fmt.Errorf("delete expired upload sessions: %w", err)
	}

	return ids, nil
}

// UploadSessionIDs returns the id of every session, expired or not.
func (s *Store) UploadSessionIDs(ctx context.Context) (map[uuid.UUID]bool, error) {
	ids, err := queryColumn[uuid.UUID](ctx, s.db, `SELECT id FROM upload_sessions`)
	if err != nil {
		return nil, fmt.Errorf("list upload sessions: %w", err)
	}

	set := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}

	return set, nil
}

// uploadSessionRow is a session with the facts, judged by the database's
// clock, that explain why a claim failed.
type uploadSessionRow struct {
	domain.UploadSession

	expired bool
	busy    bool
}

// uploadSessionState returns ErrUploadSessionNotFound for a session of
// another map or user, so a session id reveals nothing to them.
func (s *Store) uploadSessionState(ctx context.Context, mapID, id uuid.UUID, createdBy string) (uploadSessionRow, error) {
	var row uploadSessionRow

	err := s.db.QueryRow(ctx, `
		SELECT id, map_uuid, created_by, size, sha256, received, created_at, expires_at,
			expires_at <= now(),
			state <> 'uploading' OR (locked_until IS NOT NULL AND locked_until > now())
		FROM upload_sessions WHERE id = $1 AND map_uuid = $2 AND created_by = $3
	`, id, mapID, createdBy).Scan(
		&row.ID, &row.MapID, &row.CreatedBy, &row.Size, &row.SHA256, &row.Offset, &row.CreatedAt, &row.ExpiresAt,
		&row.expired, &row.busy,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return uploadSessionRow{}, domain.ErrUploadSessionNotFound
	}

	if err != nil {
		return uploadSessionRow{}, fmt.Errorf("get upload session: %w", err)
	}

	return row, nil
}
