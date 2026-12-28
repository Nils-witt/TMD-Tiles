package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler/auditlog"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/uploadparts"
	"nilswitt.dev/tmd-tiles/internal/usecase/access"
)

const (
	// UploadSessionTTL is how long an upload session lives, counted from its
	// creation and not extended by chunks. Whatever isn't completed by then is
	// deleted.
	UploadSessionTTL = 24 * time.Hour
	// maxUploadChunkSize caps one PATCH body, so that a chunk is quick to
	// resend and fits proxies with a smaller body limit than MAX_UPLOAD_BYTES.
	maxUploadChunkSize = 32 << 20 // 32 MiB
	// maxOpenUploadSessions caps a user's unexpired sessions, and with them
	// the disk space one user can hold in part files.
	maxOpenUploadSessions = 3
	// uploadChunkLease outlasts the server's ReadTimeout, so a chunk is never
	// still being read when its lease runs out.
	uploadChunkLease = 10 * time.Minute
	// uploadCompleteLease outlasts hashing, extracting and archiving the
	// largest archive MAX_UPLOAD_BYTES allows.
	uploadCompleteLease = time.Hour
)

// The headers of the resumable upload protocol.
const (
	headerUploadOffset  = "Upload-Offset"
	headerUploadLength  = "Upload-Length"
	headerUploadExpires = "Upload-Expires"
)

var sha256HexRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// uploadSessionRequest is the body of POST /maps/{id}/uploads.
type uploadSessionRequest struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// UploadSessionCreateHandler serves POST /maps/{id}/uploads, which starts a
// resumable upload of a new version of the map. maxSize caps the archive in
// bytes.
func UploadSessionCreateHandler(st *postgres.Store, dataRoot string, maxSize int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mapID, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok || !requireMapPermission(w, r, st, mapID, access.ActionUploadVersion) || !requireNotSynced(w, r, st, mapID) {
			return
		}

		var body uploadSessionRequest
		if !httputil.DecodeJSON(w, r, &body) {
			return
		}

		digest := strings.ToLower(body.SHA256)

		switch {
		case body.Size <= 0 || body.Size > maxSize:
			http.Error(w, fmt.Sprintf("size must be between 1 and %d bytes", maxSize), http.StatusBadRequest)
			return
		case !sha256HexRE.MatchString(digest):
			http.Error(w, "sha256 must be the archive's SHA-256 as 64 hex digits", http.StatusBadRequest)
			return
		}

		session, err := st.CreateUploadSession(r.Context(), domain.NewUploadSession{
			MapID: mapID, CreatedBy: auth.UsernameFromContext(r.Context()), Size: body.Size, SHA256: digest,
			TTL: UploadSessionTTL, MaxOpen: maxOpenUploadSessions,
		})
		if err != nil {
			writeUploadSessionError(w, err)
			return
		}

		if err := uploadparts.Create(dataRoot, session.ID); err != nil {
			slog.ErrorContext(r.Context(), "failed to create upload part file", "upload_id", session.ID, "error", err)
			discardUploadSession(r.Context(), st, dataRoot, session.ID)
			http.Error(w, "failed to prepare upload", http.StatusInternalServerError)

			return
		}

		w.Header().Set("Location", "/maps/"+mapID.String()+"/uploads/"+session.ID.String())
		setUploadHeaders(w, session)
		httputil.WriteJSON(w, http.StatusCreated, session)
	}
}

// UploadSessionGetHandler serves GET and HEAD /maps/{id}/uploads/{uploadId},
// where a client finds out where to resume.
func UploadSessionGetHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mapID, uploadID, ok := uploadSessionPath(w, r, st)
		if !ok {
			return
		}

		session, err := st.GetUploadSession(r.Context(), mapID, uploadID, auth.UsernameFromContext(r.Context()))
		if err != nil {
			writeUploadSessionError(w, err)
			return
		}

		setUploadHeaders(w, session)
		httputil.WriteJSON(w, http.StatusOK, session)
	}
}

// UploadSessionPatchHandler serves PATCH /maps/{id}/uploads/{uploadId}: the
// body is the chunk that starts at the Upload-Offset header. A chunk is
// stored whole or not at all, so after any failure the client asks for the
// offset and sends the chunk again.
func UploadSessionPatchHandler(st *postgres.Store, dataRoot string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mapID, uploadID, ok := uploadSessionPath(w, r, st)
		if !ok {
			return
		}

		offset, err := strconv.ParseInt(r.Header.Get(headerUploadOffset), 10, 64)
		if err != nil || offset < 0 {
			http.Error(w, "the Upload-Offset header must be a non-negative integer", http.StatusBadRequest)
			return
		}

		session, err := st.ClaimUploadChunk(r.Context(), mapID, uploadID, auth.UsernameFromContext(r.Context()), offset, uploadChunkLease)
		if err != nil {
			writeUploadClaimError(w, session, err)
			return
		}

		// Recorded even if the client hangs up, so the lease isn't held.
		ctx := context.WithoutCancel(r.Context())
		limit := min(maxUploadChunkSize, session.Size-offset)

		end, err := uploadparts.WriteChunk(dataRoot, uploadID, offset, http.MaxBytesReader(w, r.Body, limit))
		if err != nil {
			failUploadChunk(ctx, w, st, dataRoot, session, err)
			return
		}

		if err := st.FinishUploadChunk(ctx, uploadID, end); err != nil {
			slog.ErrorContext(ctx, "failed to record upload chunk", "upload_id", uploadID, "error", err)
			releaseUploadSession(ctx, st, uploadID)
			http.Error(w, "failed to record chunk", http.StatusInternalServerError)

			return
		}

		session.Offset = end
		setUploadHeaders(w, session)
		w.WriteHeader(http.StatusNoContent)
	}
}

// UploadSessionCompleteHandler serves POST
// /maps/{id}/uploads/{uploadId}/complete. Only here, with every byte received
// and the checksum matching, does the archive become the map's new version.
func UploadSessionCompleteHandler(st *postgres.Store, dataRoot string, perms tilearchive.ArchivePerms) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mapID, uploadID, ok := uploadSessionPath(w, r, st)
		if !ok || !requireNotSynced(w, r, st, mapID) {
			return
		}

		actor := auth.UsernameFromContext(r.Context())

		session, err := st.ClaimUploadCompletion(r.Context(), mapID, uploadID, actor, uploadCompleteLease)
		if err != nil {
			writeUploadClaimError(w, session, err)
			return
		}

		// From here the session is either released or deleted, whatever the
		// client does.
		ctx := context.WithoutCancel(r.Context())

		if !verifyUploadChecksum(ctx, w, st, dataRoot, session) {
			return
		}

		m, verr := publishVersion(ctx, st, dataRoot, perms, mapID, actor, uploadparts.Path(dataRoot, uploadID))
		if verr != nil {
			if verr.status >= http.StatusInternalServerError {
				releaseUploadSession(ctx, st, uploadID)
			} else {
				discardUploadSession(ctx, st, dataRoot, uploadID)
			}

			http.Error(w, verr.msg, verr.status)

			return
		}

		discardUploadSession(ctx, st, dataRoot, uploadID)
		auditlog.Record(r, st, auditlog.MapVersion("upload", mapID, m.CurrentVersion))
		httputil.WriteJSON(w, http.StatusCreated, m)
	}
}

// UploadSessionDeleteHandler serves DELETE /maps/{id}/uploads/{uploadId}, for
// a client that gives up before the session expires.
func UploadSessionDeleteHandler(st *postgres.Store, dataRoot string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mapID, uploadID, ok := uploadSessionPath(w, r, st)
		if !ok {
			return
		}

		if err := st.AbortUploadSession(r.Context(), mapID, uploadID, auth.UsernameFromContext(r.Context())); err != nil {
			writeUploadSessionError(w, err)
			return
		}

		// The sweeper removes the part file if this fails.
		if err := uploadparts.Remove(dataRoot, uploadID); err != nil {
			slog.ErrorContext(r.Context(), "failed to remove upload part file", "upload_id", uploadID, "error", err)
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// uploadSessionPath parses the map and session ids and checks that the caller
// may still upload versions of the map: losing that right ends the upload.
func uploadSessionPath(w http.ResponseWriter, r *http.Request, st *postgres.Store) (mapID, uploadID uuid.UUID, ok bool) {
	mapID, ok = httputil.PathUUID(w, r, "id", "map id")
	if !ok {
		return uuid.UUID{}, uuid.UUID{}, false
	}

	uploadID, ok = httputil.PathUUID(w, r, "uploadId", "upload id")
	if !ok {
		return uuid.UUID{}, uuid.UUID{}, false
	}

	if !requireMapPermission(w, r, st, mapID, access.ActionUploadVersion) {
		return uuid.UUID{}, uuid.UUID{}, false
	}

	return mapID, uploadID, true
}

// verifyUploadChecksum answers and discards the session if the part file
// isn't the archive the client announced.
func verifyUploadChecksum(ctx context.Context, w http.ResponseWriter, st *postgres.Store, dataRoot string, session domain.UploadSession) bool {
	digest, err := uploadparts.SHA256(dataRoot, session.ID, session.Size)
	if errors.Is(err, uploadparts.ErrDataLost) {
		discardUploadSession(ctx, st, dataRoot, session.ID)
		http.Error(w, "the upload's data was lost; start a new upload", http.StatusGone)

		return false
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to hash upload", "upload_id", session.ID, "error", err)
		releaseUploadSession(ctx, st, session.ID)
		http.Error(w, "failed to verify upload", http.StatusInternalServerError)

		return false
	}

	if digest != session.SHA256 {
		discardUploadSession(ctx, st, dataRoot, session.ID)
		http.Error(w, "the uploaded data doesn't match the announced sha256; start a new upload", http.StatusUnprocessableEntity)

		return false
	}

	return true
}

// failUploadChunk answers a chunk WriteChunk couldn't store. Only lost data
// ends the session; otherwise the client can send the chunk again.
func failUploadChunk(ctx context.Context, w http.ResponseWriter, st *postgres.Store, dataRoot string, session domain.UploadSession, err error) {
	if errors.Is(err, uploadparts.ErrDataLost) {
		discardUploadSession(ctx, st, dataRoot, session.ID)
		http.Error(w, "the upload's data was lost; start a new upload", http.StatusGone)

		return
	}

	releaseUploadSession(ctx, st, session.ID)

	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		http.Error(w, "chunk is larger than 32 MiB or than what is left of the upload", http.StatusRequestEntityTooLarge)
		return
	}

	// Most often the client hung up mid-chunk; then nobody reads this.
	slog.InfoContext(ctx, "upload chunk not stored", "upload_id", session.ID, "error", err)
	http.Error(w, "failed to store chunk", http.StatusBadRequest)
}

func releaseUploadSession(ctx context.Context, st *postgres.Store, id uuid.UUID) {
	// The lease runs out by itself if this fails.
	if err := st.ReleaseUploadSession(ctx, id); err != nil {
		slog.ErrorContext(ctx, "failed to release upload session", "upload_id", id, "error", err)
	}
}

// discardUploadSession deletes the session and its part file. What it can't
// delete, the sweeper removes after the session expires.
func discardUploadSession(ctx context.Context, st *postgres.Store, dataRoot string, id uuid.UUID) {
	if err := st.DeleteUploadSession(ctx, id); err != nil {
		slog.ErrorContext(ctx, "failed to delete upload session", "upload_id", id, "error", err)
		return
	}

	if err := uploadparts.Remove(dataRoot, id); err != nil {
		slog.ErrorContext(ctx, "failed to remove upload part file", "upload_id", id, "error", err)
	}
}

func setUploadHeaders(w http.ResponseWriter, session domain.UploadSession) {
	w.Header().Set(headerUploadOffset, strconv.FormatInt(session.Offset, 10))
	w.Header().Set(headerUploadLength, strconv.FormatInt(session.Size, 10))
	w.Header().Set(headerUploadExpires, session.ExpiresAt.UTC().Format(time.RFC3339))
}

// writeUploadClaimError answers a failed claim. On a conflict about the
// offset it tells the client where the received data ends.
func writeUploadClaimError(w http.ResponseWriter, session domain.UploadSession, err error) {
	if errors.Is(err, domain.ErrUploadOffsetMismatch) || errors.Is(err, domain.ErrUploadIncomplete) {
		setUploadHeaders(w, session)
	}

	writeUploadSessionError(w, err)
}

func writeUploadSessionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrMapNotFound):
		http.Error(w, "map not found", http.StatusNotFound)
	case errors.Is(err, domain.ErrUploadSessionNotFound):
		http.Error(w, "upload not found", http.StatusNotFound)
	case errors.Is(err, domain.ErrUploadSessionExpired):
		http.Error(w, "upload expired; its data is deleted", http.StatusGone)
	case errors.Is(err, domain.ErrUploadSessionBusy):
		http.Error(w, "upload is in use by another request", http.StatusConflict)
	case errors.Is(err, domain.ErrUploadOffsetMismatch):
		http.Error(w, "Upload-Offset doesn't match the received data; see the Upload-Offset response header", http.StatusConflict)
	case errors.Is(err, domain.ErrUploadIncomplete):
		http.Error(w, "upload is not complete; see the Upload-Offset response header", http.StatusConflict)
	case errors.Is(err, domain.ErrUploadSessionLimit):
		http.Error(w, "too many open uploads; complete or delete one first", http.StatusTooManyRequests)
	default:
		http.Error(w, "failed to access upload", http.StatusInternalServerError)
	}
}
