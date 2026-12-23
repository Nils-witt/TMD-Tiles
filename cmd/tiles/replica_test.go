package main

import (
	"context"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-kit/instance"
	"nilswitt.dev/tmd-kit/offlinepass"
	"nilswitt.dev/tmd-kit/oidcauth"
	"nilswitt.dev/tmd-kit/replica"
	"nilswitt.dev/tmd-kit/serverid"
	"nilswitt.dev/tmd-kit/serverkey"

	"nilswitt.dev/tmd-tiles/internal/config"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

const (
	syncTimeout = 20 * time.Second
	testSubject = "s1"
)

// testStack is the part of a stack this server needs: the API with its keys
// and its list of caches.
type testStack struct {
	cfg        config.Config
	key        *rsa.PrivateKey
	id, public string
}

func newTestStack(t *testing.T, role instance.Role, caches func() []replica.Instance) testStack {
	t.Helper()

	keys := t.TempDir()

	id, _, err := serverid.EnsureServerUUID(keys)
	if err != nil {
		t.Fatal(err)
	}

	key, err := serverkey.EnsureLoadPrivateKey(keys)
	if err != nil {
		t.Fatal(err)
	}

	public, err := serverkey.PublicKeyPEM(key)
	if err != nil {
		t.Fatal(err)
	}

	list, err := replica.NewHandler(nil, replica.HandlerOptions{
		ID:        id.String(),
		PublicKey: func(context.Context, string) (*rsa.PublicKey, error) { return nil, nil }, //nolint:nilnil // unknown
		Directory: &replica.Directory{Key: key, Instances: func(context.Context) ([]replica.Instance, error) { return caches(), nil }},
	})
	if err != nil {
		t.Fatal(err)
	}

	api := http.NewServeMux()
	api.Handle(instance.Path+"/", http.StripPrefix(instance.Path, list))
	api.HandleFunc("/auth/me", func(http.ResponseWriter, *http.Request) {})

	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)

	return testStack{
		cfg: config.Config{
			DataRoot: t.TempDir(), Archives: config.Archives{FileMode: 0o600, DirMode: 0o750}, Logout: config.Logout{Retention: time.Hour},
			Instance: instance.Config{Role: role, KeysDir: keys, APIURL: srv.URL, AllowHTTP: true},
		},
		key: key, id: id.String(), public: public,
	}
}

// startReplication gives cfg a database of its own and runs its part.
func startReplication(t *testing.T, name string, cfg *config.Config) (*replication, *postgres.Store, *events.Hub) {
	t.Helper()

	dsn, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}

	admin, err := postgres.NewStore(t.Context(), dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()

	for _, sql := range []string{"DROP DATABASE IF EXISTS " + name + " WITH (FORCE)", "CREATE DATABASE " + name} {
		if _, err := admin.Pool().Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}

	dsn.Path = "/" + name
	cfg.DatabaseURL = dsn.String()

	st, err := initStore(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(st.Close)

	hub := events.NewHub()

	r, err := openReplication(t.Context(), cfg, st, hub)
	if err != nil {
		t.Fatal(err)
	}

	if r.logouts, err = startLogouts(t.Context(), cfg, nil, st, hub); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() { defer close(done); r.node.Run(ctx) }()

	t.Cleanup(func() { cancel(); <-done })

	return r, st, hub
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()

	for deadline := time.Now().Add(syncTimeout); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("waited in vain for %s", what)
		}
	}
}

// addVersion stores a version of a new map at the cloud, as an upload does.
func addVersion(t *testing.T, st *postgres.Store, dataRoot, username string) uuid.UUID {
	t.Helper()

	m, err := st.CreateMap(t.Context(), domain.NewMap{Name: "Region", CreatedBy: username})
	if err != nil {
		t.Fatal(err)
	}

	if m, err = st.IncrementMapVersion(t.Context(), m.UUID, username, nil); err != nil {
		t.Fatal(err)
	}

	dir := tilearchive.MapVersionDir(dataRoot, m.UUID, m.CurrentVersion)
	if err := os.MkdirAll(filepath.Join(dir, "0", "0"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "0", "0", "0.png"), []byte("tile"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := tilearchive.WriteVersionArchive(dir, tilearchive.MapVersionArchivePath(dataRoot, m.UUID, m.CurrentVersion), 0o600); err != nil {
		t.Fatal(err)
	}

	return m.UUID
}

func TestCache_FollowsTheCloudWithItsTiles(t *testing.T) {
	t.Parallel()

	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database integration test")
	}

	var cache testStack

	cloud := newTestStack(t, instance.RoleCloud, func() []replica.Instance {
		return []replica.Instance{{Name: "ELW 1", ServerID: cache.id, PublicKey: cache.public}}
	})
	cache = newTestStack(t, instance.RoleCache, func() []replica.Instance { return nil })

	cloudRepl, cloudStore, _ := startReplication(t, "tiles_cloud", &cloud.cfg)

	srv := httptest.NewServer(cloudRepl.node.Handler())
	t.Cleanup(srv.Close)

	public := filepath.Join(t.TempDir(), "cloud.pem")
	if err := os.WriteFile(public, []byte(cloud.public), 0o600); err != nil {
		t.Fatal(err)
	}

	cache.cfg.Instance.CloudURL, cache.cfg.Instance.CloudServerID, cache.cfg.Instance.CloudPublicKeyFile = srv.URL, cloud.id, public
	cacheRepl, cacheStore, hub := startReplication(t, "tiles_cache", &cache.cfg)

	sub := hub.Subscribe(func(context.Context, domain.Event) bool { return false })
	defer sub.Close()

	user, err := cloudStore.CreateOIDCUser(t.Context(), "anna", "https://idp.example", testSubject)
	if err != nil {
		t.Fatal(err)
	}

	if err := cloudStore.RecordAuditLog(t.Context(), "anna", domain.ActionCreate, domain.EntityAPIKey, "k1", ""); err != nil {
		t.Fatal(err)
	}

	mapID := addVersion(t, cloudStore, cloud.cfg.DataRoot, user.Username)
	if err := cloudRepl.recorder.Record(t.Context()); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), syncTimeout)
	defer cancel()

	if ev, err := sub.Next(ctx); err != nil || ev.Type != domain.TypeResync {
		t.Errorf("clients of the cache get %+v, %v", ev, err)
	}

	tile := filepath.Join(tilearchive.MapVersionDir(cache.cfg.DataRoot, mapID, "1"), "0", "0", "0.png")

	eventually(t, "the tile", func() bool {
		_, _ = cacheRepl.files.Pass(t.Context())
		got, err := os.ReadFile(tile)

		return err == nil && string(got) == "tile"
	})

	entries, err := cacheStore.ListAuditLogs(t.Context(), domain.AuditLogFilter{})
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		if e.EntityType == domain.EntityAPIKey {
			t.Errorf("the cache has the audit entry %+v", e)
		}
	}

	checkOfflinePass(t, &cache.cfg, cacheStore, cloud.key)
}

// checkOfflinePass signs in at the cache as a user of the cloud, and as one
// who never was there.
func checkOfflinePass(t *testing.T, cfg *config.Config, st *postgres.Store, cloudKey *rsa.PrivateKey) {
	t.Helper()

	passes, err := offlinepass.NewIssuer(cloudKey, 0)
	if err != nil {
		t.Fatal(err)
	}

	accessTokens, err := newAccessTokens(cfg, nil, st)
	if err != nil {
		t.Fatal(err)
	}

	for subject, want := range map[string]string{testSubject: "anna", "s2": ""} {
		raw, _, err := passes.Issue(&oidcauth.Principal{Issuer: "https://idp.example", Subject: subject, Username: "someone"})
		if err != nil {
			t.Fatal(err)
		}

		token, handled, err := accessTokens.AuthenticateAccessToken(t.Context(), raw)
		if !handled || token.Username != want || (err == nil) != (want != "") || err == nil && !token.ReadOnly {
			t.Errorf("the pass of %s signs in %+v, %t, %v", subject, token, handled, err)
		}
	}

	if users, err := st.ListUsers(t.Context(), domain.UserFilter{}); err != nil || len(users) != 1 {
		t.Errorf("the cache has the users %+v, %v", users, err)
	}
}
