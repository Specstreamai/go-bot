package spaces

import (
	"encoding/json"
	"net"
	"net/http"
)

// AgentPreviewHandler serves the actual compiled interface and a scoped,
// read-only SDK bridge on the account Host's loopback listener. It exposes no
// Host token, publishing, data writes or action approval to the page.
func (s *Store) AgentPreviewHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /preview/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		v, err := s.Get(r.Context(), id)
		if err != nil || v.Archived {
			http.NotFound(w, r)
			return
		}
		var document string
		if build := r.URL.Query().Get("buildId"); build != "" {
			candidate, e := s.Build(r.Context(), id, build)
			if e != nil || candidate.Status != "ready" {
				http.NotFound(w, r)
				return
			}
			document = candidate.HTML
		} else {
			release, e := s.Release(r.Context(), id, 0)
			if e != nil {
				http.NotFound(w, r)
				return
			}
			document = release.HTML
		}
		document = MediaDocument(document, "http://"+r.Host+"/v1/spaces/"+id+"/assets/", "", true)
		encoded, _ := json.Marshal(document)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline' data:; style-src 'unsafe-inline'; frame-src 'self'; connect-src 'self'; img-src 'self' data:; media-src 'self'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'")
		_, _ = w.Write([]byte(agentPreviewHead + string(encoded) + agentPreviewTail))
	})
	mux.HandleFunc("POST /preview/{id}/read", func(w http.ResponseWriter, r *http.Request) {
		var message struct {
			Channel string          `json:"channel"`
			ID      string          `json:"id"`
			Method  string          `json:"method"`
			Args    json.RawMessage `json:"args"`
		}
		if err := decode(w, r, &message); err != nil || message.Channel != "go-bot-space" || message.ID == "" || len(message.ID) > 64 {
			respond(w, nil, ErrInvalid)
			return
		}
		reply := map[string]any{"channel": "go-bot-space-result", "id": message.ID}
		switch message.Method {
		case "data.read", "actionRuns.get", "state.read", "assets.get", "assets.thumbnail":
		default:
			reply["code"], reply["error"] = "read_only", "This preview cannot save changes. Open the published Space to save."
			respond(w, reply, nil)
			return
		}
		var args struct {
			ID      string `json:"id"`
			AssetID string `json:"assetId"`
		}
		if len(message.Args) > 0 && json.Unmarshal(message.Args, &args) != nil {
			respond(w, nil, ErrInvalid)
			return
		}
		id := r.PathValue("id")
		var value any
		var err error
		switch message.Method {
		case "assets.get":
			value, err = s.Asset(r.Context(), id, args.AssetID)
		case "assets.thumbnail":
			var asset Asset
			asset, err = s.Asset(r.Context(), id, args.AssetID)
			value = map[string]any{"processing": asset.Status == "processing"}
			if err == nil && (asset.HasThumbnail || asset.MIME == "image/svg+xml") {
				value = map[string]any{"url": "http://" + r.Host + "/v1/spaces/" + id + "/assets/" + asset.ID + "/content?variant=thumbnail"}
			}
		case "data.read":
			value, err = s.ReadData(r.Context(), id)
		case "actionRuns.get":
			value, err = s.ActionRun(r.Context(), id, args.ID)
		case "state.read":
			value, err = s.State(r.Context(), id)
		}
		if err != nil {
			reply["error"], reply["code"] = "Preview read failed.", "request_failed"
		} else {
			reply["value"] = value
		}
		respond(w, reply, nil)
	})
	mux.HandleFunc("GET /v1/spaces/{id}/assets/{assetId}/content", s.serveAsset)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remote, _, err := net.SplitHostPort(r.RemoteAddr)
		host, _, hostErr := net.SplitHostPort(r.Host)
		if err != nil || hostErr != nil || !net.ParseIP(remote).IsLoopback() || !net.ParseIP(host).IsLoopback() {
			http.NotFound(w, r)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		mux.ServeHTTP(w, r)
	})
}

const agentPreviewHead = `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Space preview</title><style>html,body{margin:0;height:100%;background:#eef0f3}iframe{display:block;border:0;width:100%;height:100dvh;margin:auto;background:white}</style></head><body><iframe title="Space preview" sandbox="allow-scripts allow-forms" referrerpolicy="no-referrer"></iframe><script>const documentSource=`
const agentPreviewTail = `;const frame=document.querySelector('iframe');window.addEventListener('message',async event=>{const m=event.data;if(event.source!==frame.contentWindow||!m||m.channel!=='go-bot-space'||typeof m.id!=='string'||m.id.length>64)return;let reply;try{const response=await fetch(location.pathname+'/read',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(m)});if(!response.ok)throw Error('Preview unavailable');reply=await response.json()}catch{reply={channel:'go-bot-space-result',id:m.id,code:'request_failed',error:'Preview request failed.'}}frame.contentWindow.postMessage(reply,'*')});frame.srcdoc=documentSource;</script></body></html>`
