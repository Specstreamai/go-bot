package host

import (
	"io"
	"net/http"

	"go-bot/extensions/catalog"
)

func servePluginCatalog(w http.ResponseWriter, r *http.Request, market *catalog.Snapshot) {
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", http.MethodPut)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
	if err != nil || market.Replace(data) != nil {
		settingsError(w, http.StatusBadRequest, "invalid_plugin_catalog")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
