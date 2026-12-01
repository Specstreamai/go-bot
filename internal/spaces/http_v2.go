package spaces

import (
	"encoding/json"
	"net/http"
)

func (s *Store) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/spaces/{id}/backups/{key}/export", s.exportBackupHTTP)
	mux.HandleFunc("GET /v1/spaces/{id}/backups/{key}", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.ReadBackup(r.Context(), r.PathValue("id"), r.PathValue("key"))
		respond(w, v, e)
	})
	mux.HandleFunc("GET /v1/spaces/{id}/state", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.State(r.Context(), r.PathValue("id"))
		respond(w, v, e)
	})
	mux.HandleFunc("GET /v1/spaces/{id}/builds", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Builds(r.Context(), r.PathValue("id"))
		respond(w, v, e)
	})
	mux.HandleFunc("GET /v1/spaces/{id}/builds/{key}", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Build(r.Context(), r.PathValue("id"), r.PathValue("key"))
		respond(w, v, e)
	})
	mux.HandleFunc("POST /v1/spaces/{id}/builds/{key}/publish", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.PublishBuild(r.Context(), r.PathValue("id"), r.PathValue("key"))
		respond(w, v, e)
	})
	mux.HandleFunc("DELETE /v1/spaces/{id}/builds/{key}", func(w http.ResponseWriter, r *http.Request) {
		e := s.CancelBuild(r.Context(), r.PathValue("id"), r.PathValue("key"))
		respond(w, map[string]bool{"cancelled": e == nil}, e)
	})
	mux.HandleFunc("GET /v1/spaces/{id}/releases", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Releases(r.Context(), r.PathValue("id"))
		respond(w, v, e)
	})
	mux.HandleFunc("POST /v1/spaces/{id}/rollback", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			TargetRevision int64 `json:"targetRevision"`
		}
		if e := decode(w, r, &in); e != nil || in.TargetRevision <= 0 {
			respond(w, nil, ErrInvalid)
			return
		}
		v, e := s.Rollback(r.Context(), r.PathValue("id"), in.TargetRevision)
		respond(w, v, e)
	})
	mux.HandleFunc("GET /v1/spaces/{id}/actions", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Actions(r.Context(), r.PathValue("id"))
		respond(w, v, e)
	})
	mux.HandleFunc("POST /v1/spaces/{id}/actions/{name}/invoke", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			RequestKey string                     `json:"requestKey"`
			Args       map[string]json.RawMessage `json:"args"`
		}
		if e := decode(w, r, &in); e != nil {
			respond(w, nil, e)
			return
		}
		v, e := s.Invoke(r.Context(), r.PathValue("id"), r.PathValue("name"), in.RequestKey, in.Args, false)
		respond(w, v, e)
	})
	mux.HandleFunc("GET /v1/spaces/{id}/action-runs", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.ActionRuns(r.Context(), r.PathValue("id"))
		respond(w, v, e)
	})
	mux.HandleFunc("GET /v1/spaces/{id}/action-runs/{key}", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.ActionRun(r.Context(), r.PathValue("id"), r.PathValue("key"))
		respond(w, v, e)
	})
	mux.HandleFunc("POST /v1/spaces/{id}/action-runs/{key}/confirm", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Confirm(r.Context(), r.PathValue("id"), r.PathValue("key"))
		respond(w, v, e)
	})
	mux.HandleFunc("POST /v1/spaces/{id}/action-runs/{key}/cancel", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.CancelActionRun(r.Context(), r.PathValue("id"), r.PathValue("key"))
		respond(w, v, e)
	})
	mux.HandleFunc("POST /v1/spaces/{id}/action-runs/{key}/retry", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			RequestKey string `json:"requestKey"`
		}
		if e := decode(w, r, &in); e != nil {
			respond(w, nil, e)
			return
		}
		v, e := s.RetryActionRun(r.Context(), r.PathValue("id"), r.PathValue("key"), in.RequestKey)
		respond(w, v, e)
	})
	mux.HandleFunc("GET /v1/spaces/{id}/refresh", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Refresh(r.Context(), r.PathValue("id"))
		if e == ErrNotFound {
			respond(w, nil, nil)
			return
		}
		respond(w, v, e)
	})
	mux.HandleFunc("PUT /v1/spaces/{id}/refresh", func(w http.ResponseWriter, r *http.Request) {
		var in Refresh
		if e := decode(w, r, &in); e != nil {
			respond(w, nil, e)
			return
		}
		v, e := s.SetRefresh(r.Context(), r.PathValue("id"), in)
		respond(w, v, e)
	})
	mux.HandleFunc("POST /v1/spaces/{id}/refresh/run", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			RequestKey string `json:"requestKey"`
		}
		if e := decode(w, r, &in); e != nil {
			respond(w, nil, e)
			return
		}
		v, e := s.RunRefresh(r.Context(), r.PathValue("id"), in.RequestKey)
		respond(w, v, e)
	})
	mux.HandleFunc("GET /v1/spaces/{id}/backups", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Backups(r.Context(), r.PathValue("id"))
		respond(w, v, e)
	})
	mux.HandleFunc("POST /v1/spaces/{id}/backups", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Backup(r.Context(), r.PathValue("id"))
		respond(w, v, e)
	})
	mux.HandleFunc("POST /v1/spaces/{id}/backups/{key}/restore", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Restore(r.Context(), r.PathValue("id"), r.PathValue("key"))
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
