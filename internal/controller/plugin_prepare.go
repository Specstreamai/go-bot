package controller

import "net/http"

func (m *Manager) preparePluginsHTTP(w http.ResponseWriter, r *http.Request, id string) {
	m.forward(w, r, id)
}
