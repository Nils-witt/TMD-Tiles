// Package sync mirrors maps, versions, aliases, layers and geo objects from
// other tile server instances, with one background worker per remote (see
// Manager).
package sync

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
)

// maxArchiveSize is the extraction limit rather than this server's
// MAX_UPLOAD_BYTES: the remote may accept larger uploads.
const maxArchiveSize = tilearchive.MaxExtractedSize

// httpTimeout is generous since archive downloads can be large and slow.
const httpTimeout = 5 * time.Minute

// apiKeyTokenTTL is well under the remote's maxAPIKeyTokenLifetime, and short
// enough that minting a token per request is simplest.
const apiKeyTokenTTL = 5 * time.Minute

// maxVersionResponseSize bounds the remote's /version answer, a few fields.
const maxVersionResponseSize = 64 << 10

// Client talks to one remote's REST API, decoding straight into the store
// types, since the remote runs the same code.
type Client struct {
	baseURL    string
	keyID      uuid.UUID
	privateKey *rsa.PrivateKey
	http       *http.Client

	// mu guards remoteUUID, read from the remote's /version on first use.
	mu         sync.Mutex
	remoteUUID uuid.UUID
}

// NewClient signs every request with a fresh RS256 JWT whose `kid` is keyID.
// Callers pass this server's UUID and key pair, registered as an API key on the
// remote: one identity for all remotes.
func NewClient(baseURL string, keyID uuid.UUID, privateKey *rsa.PrivateKey) *Client {
	return &Client{
		baseURL:    strings.TrimSuffix(baseURL, "/"),
		keyID:      keyID,
		privateKey: privateKey,
		http:       &http.Client{Timeout: httpTimeout},
	}
}

// audience returns the remote's server UUID, which the remote requires as the
// `aud` of every API-key JWT, so a token sent to one remote is useless on
// another. It asks the remote's unauthenticated /version once and remembers
// the answer.
func (c *Client) audience(ctx context.Context) (uuid.UUID, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.remoteUUID != uuid.Nil {
		return c.remoteUUID, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/version", nil)
	if err != nil {
		return uuid.Nil, fmt.Errorf("build request for /version: %w", err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return uuid.Nil, fmt.Errorf("request /version: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return uuid.Nil, &StatusError{Path: "/version", Status: resp.StatusCode}
	}

	var version struct {
		ServerUUID uuid.UUID `json:"serverUuid"`
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxVersionResponseSize)).Decode(&version); err != nil {
		return uuid.Nil, fmt.Errorf("decode response for /version: %w", err)
	}

	if version.ServerUUID == uuid.Nil {
		return uuid.Nil, errors.New("remote /version names no server uuid")
	}

	c.remoteUUID = version.ServerUUID

	return c.remoteUUID, nil
}

// signToken leaves `sub` unset: the remote takes the identity from `kid` and
// never trusts it. `aud` names the remote (see audience).
func (c *Client) signToken(ctx context.Context) (string, error) {
	audience, err := c.audience(ctx)
	if err != nil {
		return "", fmt.Errorf("look up remote server uuid: %w", err)
	}

	now := time.Now()
	claims := jwt.RegisteredClaims{
		Audience:  jwt.ClaimStrings{audience.String()},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(apiKeyTokenTTL)),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = c.keyID.String()

	return token.SignedString(c.privateKey)
}

func (c *Client) newRequest(ctx context.Context, path string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("build request for %s: %w", path, err)
	}

	token, err := c.signToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("sign api key jwt for %s: %w", path, err)
	}

	req.Header.Set("Authorization", "Bearer "+token)

	return req, nil
}

// DialEvents opens the remote's /ws change stream; the caller must close it.
// The remote filters events by the same API key's permissions as REST calls.
func (c *Client) DialEvents(ctx context.Context) (*websocket.Conn, error) {
	token, err := c.signToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("sign api key jwt for websocket: %w", err)
	}

	header := http.Header{"Authorization": []string{"Bearer " + token}}

	// Dial maps http(s):// to ws(s):// itself.
	conn, resp, err := websocket.Dial(ctx, c.baseURL+"/ws", &websocket.DialOptions{HTTPClient: c.http, HTTPHeader: header})
	if err != nil {
		return nil, fmt.Errorf("dial %s/ws: %w", c.baseURL, err)
	}

	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}

	return conn, nil
}

// StatusError reports a remote answering other than 200 OK.
type StatusError struct {
	Path   string
	Status int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("request %s: unexpected status %d", e.Path, e.Status)
}

func (c *Client) getJSON(ctx context.Context, path string, v any) error {
	req, err := c.newRequest(ctx, path)
	if err != nil {
		return err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("request %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return &StatusError{Path: path, Status: resp.StatusCode}
	}

	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("decode response for %s: %w", path, err)
	}

	return nil
}

// ListMaps returns the maps the client's API key sees on the remote.
func (c *Client) ListMaps(ctx context.Context) ([]domain.MapRecord, error) {
	var maps []domain.MapRecord
	if err := c.getJSON(ctx, "/maps", &maps); err != nil {
		return nil, err
	}

	return maps, nil
}

// ListVersions returns mapID's versions on the remote.
func (c *Client) ListVersions(ctx context.Context, mapID uuid.UUID) ([]domain.MapVersionRecord, error) {
	var versions []domain.MapVersionRecord
	if err := c.getJSON(ctx, "/maps/"+mapID.String()+"/versions", &versions); err != nil {
		return nil, err
	}

	return versions, nil
}

// ListAliases returns mapID's aliases on the remote.
func (c *Client) ListAliases(ctx context.Context, mapID uuid.UUID) ([]domain.MapVersionAlias, error) {
	var aliases []domain.MapVersionAlias
	if err := c.getJSON(ctx, "/maps/"+mapID.String()+"/aliases", &aliases); err != nil {
		return nil, err
	}

	return aliases, nil
}

// ListGeoObjects returns the geo objects of mapID's version on the remote.
func (c *Client) ListGeoObjects(ctx context.Context, mapID uuid.UUID, version string) ([]domain.GeoObjectRecord, error) {
	var objs []domain.GeoObjectRecord

	path := "/maps/" + mapID.String() + "/version/" + url.PathEscape(version) + "/geo-objects"
	if err := c.getJSON(ctx, path, &objs); err != nil {
		return nil, err
	}

	return objs, nil
}

// ListMapLayers returns layer metadata without data. A remote predating layers
// answers 404 as a *StatusError.
func (c *Client) ListMapLayers(ctx context.Context, mapID uuid.UUID, version string) ([]domain.MapLayerInfo, error) {
	var layers []domain.MapLayerInfo
	if err := c.getJSON(ctx, layersPath(mapID, version), &layers); err != nil {
		return nil, err
	}

	return layers, nil
}

// GetMapLayer returns one layer's GeoJSON document from the remote.
func (c *Client) GetMapLayer(ctx context.Context, mapID uuid.UUID, version, name string) (json.RawMessage, error) {
	var data json.RawMessage
	if err := c.getJSON(ctx, layersPath(mapID, version)+"/"+url.PathEscape(name), &data); err != nil {
		return nil, err
	}

	return data, nil
}

func layersPath(mapID uuid.UUID, version string) string {
	return "/maps/" + mapID.String() + "/version/" + url.PathEscape(version) + "/layers"
}

// ListGeoObjectGroups returns the groups of mapID's version. A remote predating
// groups answers 404 as a *StatusError.
func (c *Client) ListGeoObjectGroups(ctx context.Context, mapID uuid.UUID, version string) ([]domain.GeoObjectGroupInfo, error) {
	var groups []domain.GeoObjectGroupInfo
	if err := c.getJSON(ctx, geoObjectGroupsPath(mapID, version), &groups); err != nil {
		return nil, err
	}

	return groups, nil
}

func geoObjectGroupsPath(mapID uuid.UUID, version string) string {
	return "/maps/" + mapID.String() + "/version/" + url.PathEscape(version) + "/geo-object-groups"
}

// DownloadArchive downloads a version archive, capped at maxArchiveSize, to a
// temp file the caller must remove.
func (c *Client) DownloadArchive(ctx context.Context, mapID uuid.UUID, version string) (tmpPath string, err error) {
	path := "/maps/" + mapID.String() + "/version/" + url.PathEscape(version) + "/archive"

	req, err := c.newRequest(ctx, path)
	if err != nil {
		return "", err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("request %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("request %s: unexpected status %d", path, resp.StatusCode)
	}

	return writeArchiveToTemp(resp.Body)
}

// writeArchiveToTemp reads at most maxArchiveSize+1 bytes, so exceeding the cap
// is detected without reading unbounded remote data.
func writeArchiveToTemp(r io.Reader) (tmpPath string, err error) {
	tmpFile, err := os.CreateTemp("", "tileserve-sync-*")
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	defer func() { _ = tmpFile.Close() }()

	written, err := io.Copy(tmpFile, io.LimitReader(r, maxArchiveSize+1))
	if err != nil {
		_ = os.Remove(tmpFile.Name())
		return "", fmt.Errorf("download archive: %w", err)
	}

	if written > maxArchiveSize {
		_ = os.Remove(tmpFile.Name())
		return "", fmt.Errorf("archive exceeds max size of %d bytes", maxArchiveSize)
	}

	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpFile.Name())
		return "", fmt.Errorf("close temp file: %w", err)
	}

	return tmpFile.Name(), nil
}
