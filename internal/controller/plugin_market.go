package controller

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"go-bot/extensions/catalog"
	"go-bot/plugin"
)

func pluginMarketRequest(r *http.Request) bool {
	return r.URL.Path == plugin.SettingsPath || strings.HasPrefix(r.URL.Path, plugin.SettingsPath+"/") ||
		r.URL.Path == "/v1/host/plugins/prepare" || r.URL.Path == "/v1/host/plugins/runtime/restart"
}

func refreshPluginMarket(r *http.Request) bool {
	return r.URL.Query().Get("refresh") == "true" ||
		r.Method == http.MethodPost && (r.URL.Path == "/v1/host/plugins/prepare" ||
			r.URL.Path == plugin.SettingsPath+"/packages" || strings.HasSuffix(r.URL.Path, "/update"))
}

// Called under the account lock, so two requests cannot deliver snapshots to
// the same Host out of order. The lock is released before plugin installation.
func (m *Manager) syncPluginCatalog(ctx context.Context, record Account, refresh bool) error {
	entries, err := m.marketEntries(ctx, refresh)
	if err != nil {
		return errors.New("plugin_catalog_unavailable")
	}
	code, err := m.requestHost(ctx, record, http.MethodPut, catalog.HostPath, entries, nil)
	if err != nil || code != http.StatusNoContent {
		return errors.New("plugin_catalog_sync_failed")
	}
	return nil
}
