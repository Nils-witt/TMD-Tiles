package addresssync

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/events"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// TestSyncerAgainstAddressServer runs the syncer against a real address-serv
// instance. It skips unless TEST_ADDRESS_SERVER_URL and
// TEST_ADDRESS_SERVER_TOKEN point at a throwaway one: it creates a street and
// leaves it behind.
func TestSyncerAgainstAddressServer(t *testing.T) {
	t.Parallel()

	baseURL, token := os.Getenv("TEST_ADDRESS_SERVER_URL"), os.Getenv("TEST_ADDRESS_SERVER_TOKEN")
	if baseURL == "" || token == "" {
		t.Skip("TEST_ADDRESS_SERVER_URL and TEST_ADDRESS_SERVER_TOKEN not set")
	}

	streetName := "Integration " + uuid.NewString()
	createStreet(t, baseURL, token, streetName)

	client := NewClient(baseURL, token)
	serverID, mapID := uuid.New(), uuid.New()
	st := newFakeStore()
	st.maps[mapID] = postgres.MapRecord{UUID: mapID, Name: "Integration", CurrentVersion: "1", AddressSyncEnabled: true}
	matched := postgres.GeoObjectRecord{UUID: uuid.New(), MapUUID: mapID, Version: "1", Name: "Matched", Street: streetName, City: testCity, Latitude: 50.7, Longitude: 7.1}
	unmatched := postgres.GeoObjectRecord{UUID: uuid.New(), MapUUID: mapID, Version: "1", Name: "Unmatched", Street: "Nowhere " + uuid.NewString()}
	st.objects[mapID] = []postgres.GeoObjectRecord{matched, unmatched}

	syncer := NewSyncer(SyncerConfig{Store: st, Remote: client, Hub: events.NewHub(), ServerID: serverID, Interval: time.Hour})

	syncer.ReconcileMap(t.Context(), mapID)

	pushed := listPushed(t, client, serverID, mapID)
	if len(pushed) != 1 || pushed[0].ExternalID == nil || *pushed[0].ExternalID != ExternalID(serverID, mapID, matched.UUID) {
		t.Fatalf("pushed %+v, want only the matched object", pushed)
	}

	if state := st.states[mapID]; state.Status != postgres.AddressSyncStatusOK || state.Synced != 1 || state.Skipped != 1 {
		t.Errorf("state = %+v, want ok with 1 synced and 1 skipped", state)
	}

	addresses, err := client.SearchAddresses(t.Context(), streetName, 5)
	if err != nil || len(addresses) != 1 || addresses[0].Street != streetName {
		t.Errorf("SearchAddresses = (%+v, %v), want the created street", addresses, err)
	}

	st.maps[mapID] = postgres.MapRecord{UUID: mapID, Name: "Integration", CurrentVersion: "1"}
	syncer.ReconcileMap(t.Context(), mapID)

	if pushed := listPushed(t, client, serverID, mapID); len(pushed) != 0 {
		t.Errorf("after disabling, pushed = %+v, want none", pushed)
	}
}

func listPushed(t *testing.T, client *Client, serverID, mapID uuid.UUID) []GeoObject {
	t.Helper()

	pushed, err := client.ListGeoObjects(t.Context(), MapPrefix(serverID, mapID))
	if err != nil {
		t.Fatal(err)
	}

	return pushed
}

func createStreet(t *testing.T, baseURL, token, name string) {
	t.Helper()

	body, err := json.Marshal(map[string]any{"name": name, "city": testCity, "district": "Beuel", "country": "DE", "latitude": 50.7, "longitude": 7.1})
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // G704: the test's own TEST_ADDRESS_SERVER_URL
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, baseURL+"/api/streets", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req) //nolint:gosec // G704: see above
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create street: status %d", resp.StatusCode)
	}
}
