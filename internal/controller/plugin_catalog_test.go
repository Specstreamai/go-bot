package controller

import (
	"go-bot/extensions/catalog"
	"go-bot/plugin"
)

func testPluginCatalog() []catalog.Entry {
	entries := []catalog.Entry{}
	for _, id := range []string{"agent-browser", "officecli"} {
		name := "@go-bot/plugin-" + id
		entries = append(entries, catalog.Entry{DefaultEnabled: true, AssetBase: "https://plugins.example/" + id + "-v0.1.0/", CatalogEntry: plugin.CatalogEntry{ID: id, Package: name, Name: id, Version: "0.1.0", Description: plugin.Localized{EN: id, ZH: id}, Icon: catalog.AssetPrefix + id + "/icon.png", License: "MIT", Maintainer: "Fixture"}, Source: plugin.Source{Type: "registry", Spec: name + "@0.1.0"}})
	}
	return entries
}
