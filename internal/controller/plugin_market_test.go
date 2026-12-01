package controller

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"go-bot/extensions/catalog"
	"go-bot/internal/config"
	"go-bot/plugin"
)

func TestMarketRefreshUpdatesHostListAndControllerAssetsFromOneCache(t *testing.T) {
	var version, requests, deliveries, installs atomic.Int32
	version.Store(1)
	assets := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.URL.Path)
	}))
	defer assets.Close()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		v := version.Load()
		if v == 0 {
			http.Error(w, "upstream unavailable", http.StatusServiceUnavailable)
			return
		}
		if requests.Load() > 1 && r.Header.Get("Cache-Control") != "no-cache" {
			t.Error("explicit refresh did not revalidate upstream metadata")
		}
		entries := []catalog.Entry{}
		for release := int32(1); release <= v; release++ {
			entry := testPluginCatalog()[0]
			entry.Version = fmt.Sprintf("0.%d.0", release)
			entry.Source.Spec = entry.Package + "@" + entry.Version
			entry.AssetBase = fmt.Sprintf("%s/release-%d/", assets.URL, release)
			entries = append(entries, entry)
		}
		_ = json.NewEncoder(w).Encode(entries)
	}))
	defer upstream.Close()
	snapshots := map[string]*catalog.Snapshot{"alice-token": catalog.NewSnapshot(), "bob-token": catalog.NewSnapshot()}
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		market := snapshots[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		if market == nil || r.Header.Get(UserHeader) != "" {
			http.Error(w, "invalid Host routing", 401)
			return
		}
		if r.URL.Path == catalog.HostPath {
			data, _ := io.ReadAll(r.Body)
			if r.Method != http.MethodPut || market.Replace(data) != nil {
				http.Error(w, "invalid Controller snapshot", 400)
				return
			}
			deliveries.Add(1)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method == http.MethodPost {
			installs.Add(1)
		}
		entries, err := market.Entries(r.Context(), false)
		if err != nil {
			http.Error(w, "Controller did not deliver the catalog", 503)
			return
		}
		view := plugin.View{Catalog: []plugin.CatalogEntry{}}
		for _, entry := range catalog.Latest(entries) {
			display := entry.CatalogEntry
			display.Icon = pluginAssetURL(display.Icon, entry.Version)
			view.Catalog = append(view.Catalog, display)
		}
		writeJSON(w, 200, view)
	}))
	defer host.Close()
	store := &memoryStore{records: map[string]Account{}}
	for _, id := range []string{"alice", "bob"} {
		store.records[id] = Account{DesiredState: running, HostID: id, HostEndpoint: host.URL, HostToken: id + "-token"}
	}
	m := New(config.Default(), nil, store)
	m.Catalog = catalog.NewRemote(upstream.URL)
	get := func(id, suffix string, want int) plugin.View {
		t.Helper()
		out := controllerCall(m, http.MethodGet, plugin.SettingsPath+suffix, id, "")
		if out.Code != want {
			t.Fatalf("%s: %d %s", suffix, out.Code, out.Body)
		}
		var view plugin.View
		if want == 200 && json.Unmarshal(out.Body.Bytes(), &view) != nil {
			t.Fatal(out.Body)
		}
		return view
	}
	if view := get("alice", "", 200); view.Catalog[0].Version != "0.1.0" {
		t.Fatal(view)
	}
	version.Store(2)
	if view := get("bob", "", 200); view.Catalog[0].Version != "0.1.0" || requests.Load() != 1 {
		t.Fatal("accounts did not share Controller's cache", view, requests.Load())
	}
	view := get("alice", "?refresh=true", 200)
	if view.Catalog[0].Version != "0.2.0" || requests.Load() != 2 {
		t.Fatal("refresh did not update the market", view, requests.Load())
	}
	out := controllerCall(m, http.MethodGet, view.Catalog[0].Icon, "", "")
	if out.Code != 200 || out.Body.String() != "/release-2/icon.png" || requests.Load() != 2 {
		t.Fatal("list and assets used different catalogs", out.Code, out.Body, requests.Load())
	}
	if view := get("bob", "", 200); view.Catalog[0].Version != "0.2.0" || requests.Load() != 2 {
		t.Fatal("the other Host retained an independent stale cache", view, requests.Load())
	}
	version.Store(0)
	before := deliveries.Load()
	get("alice", "?refresh=true", 503)
	if deliveries.Load() != before {
		t.Fatal("a failed refresh was forwarded as success")
	}
	if view := get("alice", "", 200); view.Catalog[0].Version != "0.2.0" {
		t.Fatal("ordinary reads lost the last valid catalog", view)
	}
	version.Store(3)
	out = controllerCall(m, http.MethodPost, plugin.SettingsPath+"/packages", "alice", `{"pluginId":"agent-browser"}`)
	var installed plugin.View
	_ = json.Unmarshal(out.Body.Bytes(), &installed)
	if out.Code != 200 || installs.Load() != 1 || installed.Catalog[0].Version != "0.3.0" {
		t.Fatal("install did not receive freshly reviewed metadata", out.Code, out.Body)
	}
	if out := controllerCall(m, http.MethodPut, catalog.HostPath, "alice", `[]`); out.Code != 404 {
		t.Fatal("public clients can replace Host's reviewed catalog", out.Code)
	}
	if _, exists := m.spec("alice", store.records["alice"]).Environment["GO_BOT_PLUGIN_CATALOG_URL"]; exists {
		t.Fatal("Controller still sends an upstream catalog URL to Host")
	}
}
