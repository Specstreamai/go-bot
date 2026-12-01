package spaces

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
)

func respond(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		status := 503
		switch {
		case errors.Is(err, ErrNotFound):
			status = 404
		case errors.Is(err, ErrConflict):
			status = 409
		case errors.Is(err, ErrInvalid):
			status = 400
		}
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]string{"error": http.StatusText(status)})
		return
	}
	json.NewEncoder(w).Encode(v)
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 3<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return ErrInvalid
	}
	return nil
}
func (s *Store) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/spaces", func(w http.ResponseWriter, r *http.Request) { v, e := s.List(r.Context()); respond(w, v, e) })
	mux.HandleFunc("POST /v1/spaces", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Title     string `json:"title"`
			Type      string `json:"type"`
			SessionID string `json:"sessionId"`
		}
		if e := decode(w, r, &in); e != nil {
			respond(w, nil, e)
			return
		}
		v, e := s.Create(r.Context(), in.Title, in.SessionID, in.Type)
		respond(w, v, e)
	})
	mux.HandleFunc("GET /v1/spaces/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Get(r.Context(), r.PathValue("id"))
		respond(w, v, e)
	})
	mux.HandleFunc("PUT /v1/spaces/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in Space
		if e := decode(w, r, &in); e != nil {
			respond(w, nil, e)
			return
		}
		in.ID = r.PathValue("id")
		v, e := s.Update(r.Context(), in)
		respond(w, v, e)
	})
	mux.HandleFunc("GET /v1/spaces/{id}/data", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.ReadData(r.Context(), r.PathValue("id"))
		respond(w, v, e)
	})
	mux.HandleFunc("PUT /v1/spaces/{id}/data", func(w http.ResponseWriter, r *http.Request) {
		var in Data
		if e := decode(w, r, &in); e != nil {
			respond(w, nil, e)
			return
		}
		v, e := s.WriteData(r.Context(), r.PathValue("id"), in)
		respond(w, v, e)
	})
	mux.HandleFunc("GET /v1/spaces/{id}/release", func(w http.ResponseWriter, r *http.Request) {
		revision := int64(0)
		if value := r.URL.Query().Get("revision"); value != "" {
			v, e := strconv.ParseInt(value, 10, 64)
			if e != nil || v <= 0 {
				respond(w, nil, ErrInvalid)
				return
			}
			revision = v
		}
		v, e := s.Release(r.Context(), r.PathValue("id"), revision)
		respond(w, v, e)
	})
	mux.HandleFunc("GET /v1/spaces/{id}/view", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.View(r.Context(), r.PathValue("id"))
		respond(w, v, e)
	})
	s.routes(mux)
	s.mediaRoutes(mux)
	return mux
}
