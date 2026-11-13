package addresssync

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

func TestClientRequests(t *testing.T) {
	t.Parallel()

	streetID := uuid.New()
	externalID := "tileserve:a:b"

	tests := []struct {
		name       string
		call       func(c *Client) error
		wantMethod string
		wantPath   string
		wantQuery  string
		status     int
		body       string
		wantErr    bool
	}{
		{
			name:       "find streets",
			call:       func(c *Client) error { _, err := c.FindStreets(t.Context(), "Haupt", "Bonn", ""); return err },
			wantMethod: http.MethodGet, wantPath: "/api/streets", wantQuery: "city=Bonn&name=Haupt",
			status: http.StatusOK, body: "[]",
		},
		{
			name:       "find house numbers",
			call:       func(c *Client) error { _, err := c.FindHouseNumbers(t.Context(), streetID, 12); return err },
			wantMethod: http.MethodGet, wantPath: "/api/house-numbers", wantQuery: "number=12&streetId=" + streetID.String(),
			status: http.StatusOK, body: "[]",
		},
		{
			name:       "list by prefix",
			call:       func(c *Client) error { _, err := c.ListGeoObjects(t.Context(), "tileserve:a:"); return err },
			wantMethod: http.MethodGet, wantPath: "/api/geo-objects", wantQuery: "externalIdPrefix=tileserve%3Aa%3A",
			status: http.StatusOK, body: "[]",
		},
		{
			name:       "upsert created",
			call:       func(c *Client) error { return c.UpsertGeoObject(t.Context(), externalID, GeoObjectInput{Name: "n"}) },
			wantMethod: http.MethodPut, wantPath: "/api/geo-objects/by-external-id/" + externalID,
			status: http.StatusCreated, body: "{}",
		},
		{
			name:       "upsert rejected",
			call:       func(c *Client) error { return c.UpsertGeoObject(t.Context(), externalID, GeoObjectInput{}) },
			wantMethod: http.MethodPut, wantPath: "/api/geo-objects/by-external-id/" + externalID,
			status: http.StatusBadRequest, body: `{"error":"name and group are required"}`, wantErr: true,
		},
		{
			name:       "delete missing counts as deleted",
			call:       func(c *Client) error { return c.DeleteGeoObject(t.Context(), externalID) },
			wantMethod: http.MethodDelete, wantPath: "/api/geo-objects/by-external-id/" + externalID,
			status: http.StatusNotFound,
		},
		{
			name:       "search",
			call:       func(c *Client) error { _, err := c.SearchAddresses(t.Context(), "Haupt 1", 5); return err },
			wantMethod: http.MethodGet, wantPath: "/api/addresses/search", wantQuery: "limit=5&q=Haupt+1",
			status: http.StatusOK, body: "[]",
		},
		{
			name: "reverse geocode",
			call: func(c *Client) error {
				_, err := c.ReverseGeocode(t.Context(), 50.7, 7.1, 5)
				return err
			},
			wantMethod: http.MethodGet, wantPath: "/api/reverse", wantQuery: "lat=50.7&limit=5&lon=7.1",
			status: http.StatusOK, body: `{"houseNumbers":[],"geoObjects":[]}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer asv_test" {
					t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
				}

				if r.Method != tt.wantMethod || r.URL.Path != tt.wantPath || r.URL.RawQuery != tt.wantQuery {
					t.Errorf("request = %s %s?%s, want %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery, tt.wantMethod, tt.wantPath, tt.wantQuery)
				}

				if r.Method == http.MethodPut {
					var in GeoObjectInput
					if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
						t.Errorf("decode body: %v", err)
					}
				}

				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			t.Cleanup(srv.Close)

			err := tt.call(NewClient(srv.URL+"/", "asv_test"))
			if (err != nil) != tt.wantErr {
				t.Errorf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestReverseGeocodeMapsHouseNumbers(t *testing.T) {
	t.Parallel()

	streetID := uuid.New()
	houseNumberID := uuid.New()
	body := `{"houseNumbers":[{"houseNumber":{"id":"` + houseNumberID.String() + `","streetId":"` + streetID.String() +
		`","number":12,"numberAddition":"a","postcode":"53111","latitude":50.71,"longitude":7.12},` +
		`"street":{"id":"` + streetID.String() + `","name":"Hauptstraße","city":"Bonn","district":"Mitte","country":"Germany"},` +
		`"distanceMeters":4.5}],"geoObjects":[]}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	got, err := NewClient(srv.URL, "asv_test").ReverseGeocode(t.Context(), 50.7, 7.1, 1)
	if err != nil {
		t.Fatalf("ReverseGeocode: %v", err)
	}

	number, addition, postcode := 12, "a", "53111"
	want := []NearbyAddress{{
		Address: Address{
			StreetID:       streetID,
			HouseNumberID:  &houseNumberID,
			Street:         "Hauptstraße",
			HouseNumber:    &number,
			NumberAddition: &addition,
			Postcode:       &postcode,
			City:           "Bonn",
			District:       "Mitte",
			Country:        "Germany",
			Latitude:       50.71,
			Longitude:      7.12,
		},
		DistanceMeters: 4.5,
	}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("ReverseGeocode = %+v, want %+v", got, want)
	}
}
