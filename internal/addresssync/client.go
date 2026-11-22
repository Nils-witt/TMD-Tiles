// Package addresssync pushes geo objects to an address-serv instance and
// searches its addresses. Each map with address sync enabled has the geo
// objects of its current version mirrored there (see Syncer), each one keyed
// by an external ID derived from this server, the map and the object.
package addresssync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	httpTimeout = 30 * time.Second
	// maxResponseSize bounds a response body. Listing a large map's geo
	// objects is the biggest answer.
	maxResponseSize = 64 << 20
	// maxErrorBodySize bounds the part of an error body kept for the message.
	maxErrorBodySize = 1 << 10
)

// Street is a street on the address server.
type Street struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	City     string    `json:"city"`
	District string    `json:"district"`
	Country  string    `json:"country"`
}

// HouseNumber is a house number on the address server.
type HouseNumber struct {
	ID             uuid.UUID `json:"id"`
	StreetID       uuid.UUID `json:"streetId"`
	Number         int       `json:"number"`
	NumberAddition *string   `json:"numberAddition,omitempty"`
	Postcode       string    `json:"postcode"`
}

// GeoObjectInput is a geo object as written to the address server.
type GeoObjectInput struct {
	Name          string     `json:"name"`
	Group         string     `json:"group"`
	StreetID      uuid.UUID  `json:"streetId"`
	HouseNumberID *uuid.UUID `json:"houseNumberId,omitempty"`
	Latitude      float64    `json:"latitude"`
	Longitude     float64    `json:"longitude"`
}

// GeoObject is a geo object as read from the address server.
type GeoObject struct {
	GeoObjectInput

	ID         uuid.UUID `json:"id"`
	ExternalID *string   `json:"externalId,omitempty"`
}

// Address is one result of an address search: a street, and one of its house
// numbers when the street has any.
type Address struct {
	StreetID       uuid.UUID  `json:"streetId"`
	HouseNumberID  *uuid.UUID `json:"houseNumberId,omitempty"`
	Street         string     `json:"street"`
	HouseNumber    *int       `json:"houseNumber,omitempty"`
	NumberAddition *string    `json:"numberAddition,omitempty"`
	Postcode       *string    `json:"postcode,omitempty"`
	City           string     `json:"city"`
	District       string     `json:"district"`
	Country        string     `json:"country"`
	Latitude       float64    `json:"latitude"`
	Longitude      float64    `json:"longitude"`
}

// NearbyAddress is one result of a reverse lookup: an address and how far
// it lies from the looked-up point.
type NearbyAddress struct {
	Address

	DistanceMeters float64 `json:"distanceMeters"`
}

// nearbyHouseNumber is one house number of address-serv's GET /api/reverse
// answer.
type nearbyHouseNumber struct {
	HouseNumber struct {
		HouseNumber

		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"houseNumber"`
	Street         Street  `json:"street"`
	DistanceMeters float64 `json:"distanceMeters"`
}

func (n nearbyHouseNumber) address() NearbyAddress {
	houseNumberID := n.HouseNumber.ID
	number := n.HouseNumber.Number
	postcode := n.HouseNumber.Postcode

	return NearbyAddress{
		Address: Address{
			StreetID:       n.Street.ID,
			HouseNumberID:  &houseNumberID,
			Street:         n.Street.Name,
			HouseNumber:    &number,
			NumberAddition: n.HouseNumber.NumberAddition,
			Postcode:       &postcode,
			City:           n.Street.City,
			District:       n.Street.District,
			Country:        n.Street.Country,
			Latitude:       n.HouseNumber.Latitude,
			Longitude:      n.HouseNumber.Longitude,
		},
		DistanceMeters: n.DistanceMeters,
	}
}

// StatusError reports an address server answer with an unexpected status.
type StatusError struct {
	Method  string
	Path    string
	Status  int
	Message string
}

func (e *StatusError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("%s %s: unexpected status %d", e.Method, e.Path, e.Status)
	}

	return fmt.Sprintf("%s %s: unexpected status %d: %s", e.Method, e.Path, e.Status, e.Message)
}

// IsStatus reports whether err is a StatusError with the given status.
func IsStatus(err error, status int) bool {
	var se *StatusError

	return errors.As(err, &se) && se.Status == status
}

// ErrNotConfigured is returned by a Client that doesn't know its address
// server yet: one waiting for service discovery to find it.
var ErrNotConfigured = errors.New("the address server is not known yet")

// Client calls an address server's REST API with an API token. Its address
// server and token can change at run time (SetEndpoint), as service
// discovery finds them.
type Client struct {
	http *http.Client

	mu      sync.RWMutex
	baseURL string
	token   string
	// onUnauthorized is called with the token the address server rejected.
	onUnauthorized func(token string)
}

// NewClient returns a Client for the address server at baseURL that sends
// token (an "asv_" API token) as its bearer token. With an empty baseURL it
// answers ErrNotConfigured until SetEndpoint is called.
func NewClient(baseURL, token string) *Client {
	return &Client{
		baseURL: strings.TrimSuffix(baseURL, "/"),
		token:   token,
		http:    &http.Client{Timeout: httpTimeout},
	}
}

// SetEndpoint points c at the address server at baseURL with token.
func (c *Client) SetEndpoint(baseURL, token string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.baseURL = strings.TrimSuffix(baseURL, "/")
	c.token = token
}

// Endpoint returns the current address server URL, empty while unknown.
func (c *Client) Endpoint() string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.baseURL
}

// Configured reports whether c knows its address server and token.
func (c *Client) Configured() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.baseURL != "" && c.token != ""
}

// OnUnauthorized has fn called with the token sent, on the request's
// goroutine, whenever the address server answers 401: the token was revoked
// or has expired. fn must return quickly.
func (c *Client) OnUnauthorized(fn func(token string)) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.onUnauthorized = fn
}

func (c *Client) endpoint() (baseURL, token string, onUnauthorized func(string)) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.baseURL, c.token, c.onUnauthorized
}

// FindStreets returns the streets whose name contains name, narrowed to city
// and district when they're set.
func (c *Client) FindStreets(ctx context.Context, name, city, district string) ([]Street, error) {
	query := url.Values{"name": {name}}
	if city != "" {
		query.Set("city", city)
	}

	if district != "" {
		query.Set("district", district)
	}

	streets := []Street{}
	err := c.do(ctx, http.MethodGet, "/api/streets?"+query.Encode(), nil, &streets, http.StatusOK)

	return streets, err
}

// FindHouseNumbers returns the house numbers of streetID with the given
// number, whatever their addition.
func (c *Client) FindHouseNumbers(ctx context.Context, streetID uuid.UUID, number int) ([]HouseNumber, error) {
	query := url.Values{"streetId": {streetID.String()}, "number": {strconv.Itoa(number)}}
	houseNumbers := []HouseNumber{}
	err := c.do(ctx, http.MethodGet, "/api/house-numbers?"+query.Encode(), nil, &houseNumbers, http.StatusOK)

	return houseNumbers, err
}

// ListGeoObjects returns the geo objects whose external ID starts with
// prefix.
func (c *Client) ListGeoObjects(ctx context.Context, prefix string) ([]GeoObject, error) {
	query := url.Values{"externalIdPrefix": {prefix}}
	objects := []GeoObject{}
	err := c.do(ctx, http.MethodGet, "/api/geo-objects?"+query.Encode(), nil, &objects, http.StatusOK)

	return objects, err
}

// UpsertGeoObject creates or replaces the geo object with externalID.
func (c *Client) UpsertGeoObject(ctx context.Context, externalID string, input GeoObjectInput) error {
	return c.do(ctx, http.MethodPut, geoObjectPath(externalID), input, nil, http.StatusOK, http.StatusCreated)
}

// DeleteGeoObject removes the geo object with externalID. One that is
// already gone counts as deleted.
func (c *Client) DeleteGeoObject(ctx context.Context, externalID string) error {
	err := c.do(ctx, http.MethodDelete, geoObjectPath(externalID), nil, nil, http.StatusNoContent)
	if IsStatus(err, http.StatusNotFound) {
		return nil
	}

	return err
}

// SearchAddresses returns up to limit addresses matching the free-text q.
func (c *Client) SearchAddresses(ctx context.Context, q string, limit int) ([]Address, error) {
	query := url.Values{"q": {q}, "limit": {strconv.Itoa(limit)}}
	addresses := []Address{}
	err := c.do(ctx, http.MethodGet, "/api/addresses/search?"+query.Encode(), nil, &addresses, http.StatusOK)

	return addresses, err
}

// ReverseGeocode returns up to limit house numbers nearest to latitude and
// longitude, nearest first.
func (c *Client) ReverseGeocode(ctx context.Context, latitude, longitude float64, limit int) ([]NearbyAddress, error) {
	query := url.Values{
		"lat":   {strconv.FormatFloat(latitude, 'f', -1, 64)},
		"lon":   {strconv.FormatFloat(longitude, 'f', -1, 64)},
		"limit": {strconv.Itoa(limit)},
	}

	var result struct {
		HouseNumbers []nearbyHouseNumber `json:"houseNumbers"`
	}

	if err := c.do(ctx, http.MethodGet, "/api/reverse?"+query.Encode(), nil, &result, http.StatusOK); err != nil {
		return nil, err
	}

	addresses := make([]NearbyAddress, 0, len(result.HouseNumbers))
	for _, n := range result.HouseNumbers {
		addresses = append(addresses, n.address())
	}

	return addresses, nil
}

func geoObjectPath(externalID string) string {
	return "/api/geo-objects/by-external-id/" + url.PathEscape(externalID)
}

// do sends body as JSON when it's non-nil and decodes the answer into out
// when it's non-nil. Any status outside want is a StatusError.
func (c *Client) do(ctx context.Context, method, path string, body, out any, want ...int) error {
	var reqBody io.Reader

	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode %s %s: %w", method, path, err)
		}

		reqBody = bytes.NewReader(encoded)
	}

	baseURL, token, onUnauthorized := c.endpoint()
	if baseURL == "" || token == "" {
		return fmt.Errorf("%s %s: %w", method, path, ErrNotConfigured)
	}

	//nolint:gosec // G704: baseURL is the operator's -address-server-url or a signed announcement's URL, both checked by httputil.ValidateBaseURL
	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, reqBody)
	if err != nil {
		return fmt.Errorf("build %s %s: %w", method, path, err)
	}

	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req) //nolint:gosec // G704: see NewRequestWithContext above
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusUnauthorized && onUnauthorized != nil {
		onUnauthorized(token)
	}

	if !slices.Contains(want, resp.StatusCode) {
		return &StatusError{Method: method, Path: path, Status: resp.StatusCode, Message: errorMessage(resp.Body)}
	}

	if out == nil {
		return nil
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseSize)).Decode(out); err != nil {
		return fmt.Errorf("decode %s %s: %w", method, path, err)
	}

	return nil
}

// errorMessage reads address-serv's {"error": "..."} body, falling back to
// an empty message.
func errorMessage(body io.Reader) string {
	var parsed struct {
		Error string `json:"error"`
	}

	if err := json.NewDecoder(io.LimitReader(body, maxErrorBodySize)).Decode(&parsed); err != nil {
		return ""
	}

	return parsed.Error
}
