package host

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-bot/extensions/catalog"
	"go-bot/plugin"
)

func TestHostUsesOnlyTheControllerProvidedCatalog(t *testing.T) {
	market := catalog.NewSnapshot()
	account, _ := hostTestAccount(t)
	manager := &hostPluginSettings{store: account, market: market}
	get := func() *httptest.ResponseRecorder {
		out := httptest.NewRecorder()
		manager.pluginsHTTP(out, httptest.NewRequest(http.MethodGet, plugin.SettingsPath+"?refresh=true", nil))
		return out
	}
	if out := get(); out.Code != http.StatusServiceUnavailable {
		t.Fatal("missing Controller metadata was silently rendered", out.Code, out.Body)
	}
	data, _ := json.Marshal(testPluginCatalog())
	deliver := func(method, body string) *httptest.ResponseRecorder {
		out := httptest.NewRecorder()
		servePluginCatalog(out, httptest.NewRequest(method, catalog.HostPath, strings.NewReader(body)), market)
		return out
	}
	if out := deliver(http.MethodPut, string(data)); out.Code != http.StatusNoContent {
		t.Fatal(out.Code, out.Body)
	}
	if out := deliver(http.MethodPut, `invalid`); out.Code != http.StatusBadRequest {
		t.Fatal(out.Code, out.Body)
	}
	if out := deliver(http.MethodGet, ""); out.Code != http.StatusMethodNotAllowed {
		t.Fatal(out.Code)
	}
	out := get()
	var view plugin.View
	if out.Code != http.StatusOK || json.Unmarshal(out.Body.Bytes(), &view) != nil || len(view.Catalog) != 2 {
		t.Fatal(out.Code, out.Body)
	}
	if len(account.Snapshot().Plugins.Packages) != 0 {
		t.Fatal("catalog delivery installed plugins or changed account settings")
	}
	if out := deliver(http.MethodPut, strings.Repeat(" ", (4<<20)+1)); out.Code != http.StatusBadRequest {
		t.Fatal("unbounded catalog accepted", out.Code)
	}
}
