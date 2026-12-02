package spaces

import (
	"net/http"
)

func (s *Store) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/spaces/{id}/state", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.State(r.Context(), r.PathValue("id"))
		respond(w, v, e)
	})
	mux.HandleFunc("PUT /v1/spaces/{id}/visibility", func(w http.ResponseWriter, r *http.Request) {
		var in Visibility
		if e := decode(w, r, &in); e != nil {
			respond(w, nil, e)
			return
		}
		v, e := s.SetVisibility(r.Context(), r.PathValue("id"), in)
		respond(w, v, e)
	})
}
