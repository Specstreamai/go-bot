package integration

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	sessionformat "go-bot/harness/session"
	"go-bot/internal/config"
	"go-bot/plugin"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDockerSpacesCompleteFlowWithoutPaidModel(t *testing.T) {
	if os.Getenv("RUN_DOCKER_INTEGRATION") != "1" {
		t.Skip("requires built Host image; no real model or connector")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
	defer cancel()
	source, e := os.ReadFile("../../internal/spaces/testdata/travel.tsx")
	if e != nil {
		t.Fatal(e)
	}
	var calls, posts, reads, browserChecks atomic.Int32
	var fail, slow atomic.Bool
	connector := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if slow.Load() {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(30 * time.Second):
			}
		}
		if r.Method == "POST" {
			if r.Header.Get("Idempotency-Key") != "travel-flight" {
				t.Error("external idempotency key missing")
			}
			if posts.CompareAndSwap(0, 1) {
			}
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"eventId":"fixture-event","idempotency":"travel-flight"}`)
			return
		}
		reads.Add(1)
		if fail.Load() {
			http.Error(w, "synthetic authorization revoked", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"title":"Updated flight","status":"on-time"}`)
	}))
	listener, e := net.Listen("tcp", "0.0.0.0:0")
	if e != nil {
		t.Fatal(e)
	}
	connector.Listener = listener
	connector.Start()
	defer connector.Close()
	connectorURL := fmt.Sprintf("http://host.docker.internal:%d/calendar", listener.Addr().(*net.TCPAddr).Port)
	model := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fixtureTitleResponse(w, r) {
			return
		}
		calls.Add(1)
		var req struct {
			Input []struct {
				Type    string          `json:"type"`
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
				CallID  string          `json:"call_id"`
				Output  string          `json:"output"`
			}
			Tools []struct{ Name string }
		}
		body, _ := io.ReadAll(r.Body)
		if json.Unmarshal(body, &req) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		var actionRunID, spaceID string
		observed, allObserved := map[string]string{}, map[string]string{}
		toolNames := map[string]bool{}
		for _, tool := range req.Tools {
			toolNames[tool.Name] = true
		}
		if !toolNames["space"] || toolNames["space_agent"] {
			t.Error("Space capabilities were not assembled by preset")
		}
		latest := 0
		for i, item := range req.Input {
			if item.Role != "user" {
				continue
			}
			var content []struct{ Text string }
			if json.Unmarshal(item.Content, &content) != nil || len(content) == 0 {
				continue
			}
			text := content[0].Text
			for _, marker := range []string{"Build complete travel flow", "Publish prepared travel space.", "Inspect published Space with agent-browser.", "Change travel heading.", "Continue original chat.", "[SPACE ACTION]"} {
				if strings.Contains(text, marker) {
					latest = i
					break
				}
			}
		}
		for i, item := range req.Input {
			if item.Type == "function_call_output" {
				key, _, _ := strings.Cut(item.CallID, "__")
				allObserved[key] = item.Output
				if i >= latest {
					observed[key] = item.Output
				}
			}
		}
		current, _ := json.Marshal(req.Input[latest:])
		raw := string(current)
		var output []map[string]any
		call := func(id, name string, args any) {
			if actionRunID != "" {
				id += "__" + actionRunID
			}
			b, _ := json.Marshal(args)
			output = []map[string]any{webCall(id, name, string(b))}
		}
		final := func(text string) {
			output = []map[string]any{{"type": "message", "id": "space-flow-final", "role": "assistant", "content": []map[string]string{{"type": "output_text", "text": text}}}}
		}
		decode := func(id string) map[string]any {
			var v map[string]any
			if json.Unmarshal([]byte(allObserved[id]), &v) != nil {
				t.Errorf("tool %s did not return JSON: %.400s", id, observed[id])
			}
			return v
		}
		spaceArgs := func(op string) map[string]any {
			v := map[string]any{"operation": op}
			if allObserved["create"] != "" {
				v["id"] = decode("create")["id"]
			}
			return v
		}
		actionPrompt := ""
		// Actions run in this original conversation; only the current input drives the response.
		for _, field := range []string{"action_run_id: ", "space_id: "} {
			if i := strings.LastIndex(raw, field); i >= 0 {
				tail := raw[i+len(field):]
				end := strings.IndexAny(tail, "\\\" ")
				if end < 0 {
					end = len(tail)
				}
				if field == "action_run_id: " {
					actionRunID = tail[:end]
				} else {
					spaceID = tail[:end]
				}
			}
		}
		if strings.Contains(raw, "Inspect published Space with agent-browser.") {
			switch {
			case observed["browser-skill"] == "":
				call("browser-skill", "skill", map[string]any{"name": "agent-browser"})
			case observed["browser-core"] == "":
				if !strings.Contains(observed["browser-skill"], "agent-browser skills get core") {
					t.Error("actual browser plugin skill missing")
				}
				call("browser-core", "shellexecute", map[string]any{"command": "agent-browser skills get core"})
			case observed["browser-preview"] == "":
				call("browser-preview", "space", spaceArgs("preview"))
			case observed["browser-open"] == "":
				url, _ := decode("browser-preview")["url"].(string)
				if !strings.HasPrefix(url, "http://127.0.0.1:") {
					t.Errorf("invalid preview URL: %s", url)
				}
				call("browser-open", "shellexecute", map[string]any{"command": "set -e\nagent-browser --session space-check set viewport 390 844\nagent-browser --session space-check open " + url + "\nagent-browser --session space-check wait iframe\nagent-browser --session space-check snapshot"})
			case observed["browser-edit"] == "":
				ref := regexp.MustCompile(`button "Edit note for Flight" \[ref=(e[0-9]+)\]`).FindStringSubmatch(observed["browser-open"])
				if len(ref) != 2 {
					t.Errorf("missing actual edit ref: %s", observed["browser-open"])
					final("Browser failed")
				} else {
					call("browser-edit", "shellexecute", map[string]any{"command": "agent-browser --session space-check click @" + ref[1] + "\nagent-browser --session space-check snapshot"})
				}
			case observed["browser-run"] == "":
				ref := regexp.MustCompile(`textbox "Personal note" \[ref=(e[0-9]+)\]`).FindStringSubmatch(observed["browser-edit"])
				if len(ref) != 2 {
					t.Errorf("missing actual input ref: %s", observed["browser-edit"])
					final("Browser failed")
				} else {
					call("browser-run", "shellexecute", map[string]any{"command": "set -e\nagent-browser --session space-check fill @" + ref[1] + " 'Preview draft'\nagent-browser --session space-check snapshot\nagent-browser --session space-check screenshot space-phone.png"})
				}
			default:
				if !strings.Contains(observed["browser-run"], "Preview draft") || !strings.Contains(observed["browser-run"], "space-phone.png") {
					t.Errorf("real browser interaction failed: %s", observed["browser-run"])
				} else {
					browserChecks.Add(1)
				}
				final("Space browser verified.")
			}
		} else if actionRunID != "" {
			if strings.Contains(raw, "action: refresh") {
				actionPrompt = "refresh"
			} else {
				actionPrompt = "calendar"
			}
			switch {
			case observed["connector"] == "":
				command := "curl --fail-with-body --silent --show-error " + connectorURL
				if actionPrompt == "calendar" {
					command = "curl --fail-with-body --silent --show-error -X POST -H 'Idempotency-Key: travel-flight' " + connectorURL
				}
				call("connector", "shellexecute", map[string]any{"command": command})
			case strings.Contains(observed["connector"], "503") || strings.Contains(observed["connector"], "permission denied"):
				final("Synthetic connector failed. No successful result.")
			case actionPrompt == "refresh" && observed["write-source"] == "":
				if observed["read-source"] == "" {
					call("read-source", "space", map[string]any{"operation": "read_data", "id": spaceID})
				} else {
					value := decode("read-source")["value"].(map[string]any)
					items := value["itinerary"].([]any)
					item := items[0].(map[string]any)["value"].(map[string]any)
					item["title"], item["status"] = "Updated flight", "on-time"
					call("write-source", "space", map[string]any{"operation": "write_data", "id": spaceID, "value": value})
				}
			case observed["complete"] == "":
				if !strings.Contains(observed["connector"], "fixture-event") && actionPrompt == "calendar" {
					final("Connector did not verify event")
					break
				}
				call("complete", "space", map[string]any{"operation": "complete_action_run", "id": spaceID, "runId": actionRunID, "value": map[string]any{"verified": true, "source": actionPrompt, "eventId": "fixture-event"}})
			default:
				final("Action finished.")
			}
		} else if strings.Contains(raw, "Continue original chat.") {
			final("Original chat remains usable.")
		} else if strings.Contains(raw, "Publish prepared travel space.") && !strings.Contains(raw, "Change travel heading.") {
			if observed["activate"] == "" {
				a := spaceArgs("publish_build")
				a["buildId"] = decode("prepare-good")["id"]
				call("activate", "space", a)
			} else {
				final("Travel space published.")
			}
		} else if strings.Contains(raw, "Change travel heading.") {
			switch {
			case observed["read-ui"] == "":
				call("read-ui", "readfile", map[string]any{"path": "Trip.tsx"})
			case observed["write-ui"] == "":
				call("write-ui", "writefile", map[string]any{"path": "Trip.tsx", "content": strings.ReplaceAll(string(source), "My trip", "Family trip")})
			case observed["prepare-ui"] == "":
				a := spaceArgs("prepare")
				a["sourcePath"] = "Trip.tsx"
				call("prepare-ui", "space", a)
			case observed["publish-ui"] == "":
				a := spaceArgs("publish_build")
				a["buildId"] = decode("prepare-ui")["id"]
				call("publish-ui", "space", a)
			default:
				final("Heading changed; data retained.")
			}
		} else {
			switch {
			case observed["skill"] == "":
				call("skill", "skill", map[string]any{"name": "space-builder"})
			case observed["platform"] == "":
				if !strings.Contains(observed["skill"], "space-builder") {
					t.Error("skill not loaded")
				}
				call("platform", "readfile", map[string]any{"path": "/root/harness/.dsh/skills/space-builder/references/platform.md"})
			case observed["create"] == "":
				if !strings.Contains(observed["platform"], "Platform v2") {
					t.Error("v2 platform contract not loaded")
				}
				call("create", "space", map[string]any{"operation": "create", "title": "Family travel"})
			case observed["seed"] == "":
				a := spaceArgs("write_data")
				a["value"] = map[string]any{"itinerary": []any{map[string]any{"id": "flight", "value": map[string]any{"title": "Flight", "note": "Pack passport", "status": "planned"}}}}
				call("seed", "space", a)
			case observed["bad-source"] == "":
				call("bad-source", "writefile", map[string]any{"path": "Trip.tsx", "content": "broken {"})
			case observed["prepare-bad"] == "":
				a := spaceArgs("prepare")
				a["sourcePath"] = "Trip.tsx"
				call("prepare-bad", "space", a)
			case observed["read-bad"] == "":
				if decode("prepare-bad")["status"] != "failed" {
					t.Error("bad build not diagnosed")
				}
				call("read-bad", "readfile", map[string]any{"path": "Trip.tsx"})
			case observed["good-source"] == "":
				call("good-source", "writefile", map[string]any{"path": "Trip.tsx", "content": string(source)})
			case observed["prepare-good"] == "":
				a := spaceArgs("prepare")
				a["sourcePath"] = "Trip.tsx"
				call("prepare-good", "space", a)
			case observed["calendar-action"] == "":
				a := spaceArgs("define_action")
				a["action"] = map[string]any{"name": "calendar", "title": "Add flight to calendar", "prompt": "Use the synthetic calendar connector at " + connectorURL + " to add this itinerary. Use stable idempotency key travel-flight and verify eventId.", "fields": map[string]any{"recordId": map[string]any{"type": "string", "required": true}}, "background": false}
				call("calendar-action", "space", a)
			case observed["refresh-action"] == "":
				a := spaceArgs("define_action")
				a["action"] = map[string]any{"name": "refresh", "title": "Refresh itinerary", "prompt": "Read synthetic source " + connectorURL + "; read the current JSON, update itinerary title/status, preserve notes and save the whole JSON.", "fields": map[string]any{}, "background": true}
				call("refresh-action", "space", a)
			case observed["refresh-config"] == "":
				a := spaceArgs("set_refresh")
				a["refresh"] = map[string]any{"action": "refresh", "everySeconds": 60, "paused": true}
				call("refresh-config", "space", a)
			default:
				for _, key := range []string{"seed", "calendar-action", "refresh-action", "refresh-config"} {
					if decode(key) == nil {
						t.Errorf("invalid tool output %s", key)
					}
				}
				final("Preview ready. Use Manage space to review and publish.")
			}
		}
		data, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"id": "space-flow", "status": "completed", "output": output}})
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: response.completed\ndata: %s\n\n", data)
	}))
	listener, e = net.Listen("tcp", "0.0.0.0:0")
	if e != nil {
		t.Fatal(e)
	}
	model.Listener = listener
	model.Start()
	defer model.Close()
	c := dockerFixtureConfig()
	c.Model.Main = config.MainModel{Provider: "custom", Name: "space-flow-local", Protocol: "responses", BaseURL: fmt.Sprintf("http://host.docker.internal:%d", listener.Addr().(*net.TCPAddr).Port), Auth: "bearer", APIKey: "synthetic-only", ContextWindow: config.ModelContextWindow}
	c.Web.Provider, c.Web.APIKey = "deepseek", "synthetic-only"
	manager := newFixtureManager(t, c)
	// Exercise only the browser plugin; unrelated default packages can have
	// their own downloads and lifecycle and are not inputs to this test.
	seedFixtureAccount(t, ctx, c, manager.account, c.Model.Main, plugin.Settings{}.Clone())

	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), 20*time.Second)
		defer done()
		if e := manager.Delete(cleanup); e != nil {
			t.Error(e)
		}
	}()
	if e = manager.Ensure(ctx); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(manager.Handler())
	defer server.Close()
	call := func(method, path string, body any, want int) json.RawMessage {
		t.Helper()
		var reader io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			reader = strings.NewReader(string(b))
		}
		req, _ := http.NewRequestWithContext(ctx, method, server.URL+path, reader)
		req.Header.Set("Content-Type", "application/json")
		res, e := server.Client().Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		alreadyInstalled := method == "POST" && path == "/v1/settings/plugins/packages" && res.StatusCode == http.StatusConflict && strings.Contains(string(b), "plugin_package_already_installed")
		if res.StatusCode != want && !alreadyInstalled {
			t.Fatalf("%s %s: %d %.1000s", method, path, res.StatusCode, b)
		}
		return b
	}
	var chat struct{ SessionID string }
	json.Unmarshal(call("POST", "/v1/sessions", nil, 201), &chat)
	var after *uint64
	turn := func(text string) {
		t.Helper()
		var accepted struct{ MessageID string }
		json.Unmarshal(call("POST", "/v1/sessions/"+chat.SessionID+"/messages", map[string]string{"content": text}, 202), &accepted)
		if accepted.MessageID == "" {
			t.Fatal("missing message ID")
		}
		r, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/v1/sessions/"+chat.SessionID+"/stream"+func() string {
			if after != nil {
				return fmt.Sprintf("?after=%d", *after)
			}
			return ""
		}(), nil)
		stream, e := server.Client().Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer stream.Body.Close()
		if stream.StatusCode != 200 {
			body, _ := io.ReadAll(stream.Body)
			t.Fatalf("open original chat: %d %s", stream.StatusCode, body)
		}
		scanner := bufio.NewScanner(stream.Body)
		scanner.Buffer(make([]byte, 4096), 2<<20)
		seen, complete := false, false
		for scanner.Scan() {
			line, ok := strings.CutPrefix(scanner.Text(), "data: ")
			if !ok {
				continue
			}
			var event sessionformat.Event
			if json.Unmarshal([]byte(line), &event) != nil || event.Type == "" {
				continue
			}
			seq := event.Seq
			after = &seq
			if event.Type == "user/message" {
				var message struct{ ID string }
				json.Unmarshal(event.Data, &message)
				if message.ID == accepted.MessageID {
					seen = true
				}
			}
			if seen && event.Type == "turn/end" {
				complete = true
				break
			}
		}
		if !complete {
			t.Fatalf("original chat did not finish input %s: %v", accepted.MessageID, scanner.Err())
		}
	}
	turn("Build complete travel flow with a preview, calendar action and initially paused background refresh. Use only the supplied synthetic services.")
	var list []struct {
		ID       string
		Revision int64
		Version  int64
	}
	json.Unmarshal(call("GET", "/v1/spaces", nil, 200), &list)
	if len(list) != 1 || list[0].Revision != 0 {
		t.Fatalf("unexpected draft %+v", list)
	}
	id := list[0].ID
	base := "/v1/spaces/" + id
	turn("Publish prepared travel space.")
	var meta struct {
		Revision int64
		Version  int64
	}
	json.Unmarshal(call("GET", base, nil, 200), &meta)
	if meta.Revision != 1 {
		t.Fatal("publication failed")
	}
	call("POST", "/v1/settings/plugins/packages", map[string]any{"pluginId": "agent-browser"}, 200)
	call("PUT", "/v1/settings/plugins/packages/%40go-bot%2Fplugin-agent-browser", map[string]any{"enabled": true}, 200)
	turn("Inspect published Space with agent-browser.")
	if browserChecks.Load() != 1 {
		t.Logf("browser caller journal: %s", manager.Journal(t, ctx, chat.SessionID))
		t.Logf("browser worker journals: %s", manager.Exec(t, ctx, "sh", "-ec", "find /root/harness/.dsh/sessions -name session.v4.jsonl -exec tail -c 9000 {} \\;"))
		t.Fatal("Standard Agent did not verify actual browser interaction")
	}
	image := manager.Exec(t, ctx, "sh", "-ec", "find /root/harness -name space-phone.png -type f -exec cat {} \\;")
	if !strings.HasPrefix(string(image), "\x89PNG") {
		t.Fatal("Space screenshot missing")
	}
	size, err := png.DecodeConfig(bytes.NewReader(image))
	if err != nil || size.Width != 390 || size.Height != 844 {
		t.Fatalf("not a phone viewport screenshot: %+v %v", size, err)
	}
	if output := os.Getenv("SPACE_BROWSER_TEST_OUTPUT"); output != "" {
		if err := os.MkdirAll(output, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(output, "space-phone.png"), image, 0600); err != nil {
			t.Fatal(err)
		}
	}
	wait := func(key, state string) {
		t.Helper()
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			var j struct {
				Status string
				Error  string
			}
			json.Unmarshal(call("GET", base+"/action-runs/"+key, nil, 200), &j)
			if j.Status == state {
				return
			}
			if j.Status == "failed" && state != "failed" {
				journal := manager.Journal(t, ctx, func() string {
					var x struct{ SessionID string }
					json.Unmarshal(call("GET", base+"/action-runs/"+key, nil, 200), &x)
					return x.SessionID
				}())
				if len(journal) > 9000 {
					journal = journal[len(journal)-9000:]
				}
				t.Logf("job journal tail: %s", journal)
				t.Fatalf("job failed: %s", j.Error)
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(100 * time.Millisecond):
			}
		}
		t.Fatal("job did not become", state)
	}
	invoke := func(key string) string {
		var j struct{ ID, Status string }
		json.Unmarshal(call("POST", base+"/actions/calendar/invoke", map[string]any{"requestKey": key, "args": map[string]string{"recordId": "flight"}}, 200), &j)
		if j.Status != "awaiting_confirmation" {
			t.Fatal(j)
		}
		return j.ID
	}
	job := invoke("calendar-once")
	if posts.Load() != 0 {
		t.Fatal("calendar wrote before confirmation")
	}
	if invoke("calendar-once") != job {
		t.Fatal("duplicate invocation")
	}
	call("POST", base+"/action-runs/"+job+"/confirm", nil, 200)
	wait(job, "succeeded")
	if posts.Load() != 1 {
		t.Fatal("calendar event not created")
	}
	var refreshed struct{ ID string }
	json.Unmarshal(call("POST", base+"/refresh/run", map[string]string{"requestKey": "refresh-ok"}, 200), &refreshed)
	wait(refreshed.ID, "succeeded")
	var page struct {
		Value struct {
			Itinerary []struct {
				ID    string            `json:"id"`
				Value map[string]string `json:"value"`
			} `json:"itinerary"`
		} `json:"value"`
	}
	json.Unmarshal(call("GET", base+"/data", nil, 200), &page)
	if len(page.Value.Itinerary) != 1 || page.Value.Itinerary[0].Value["note"] != "Pack passport" || page.Value.Itinerary[0].Value["title"] != "Updated flight" {
		t.Fatalf("refresh lost data %+v", page)
	}
	fail.Store(true)
	json.Unmarshal(call("POST", base+"/refresh/run", map[string]string{"requestKey": "refresh-failure"}, 200), &refreshed)
	wait(refreshed.ID, "failed")
	fail.Store(false)
	json.Unmarshal(call("POST", base+"/refresh/run", map[string]string{"requestKey": "refresh-recovery"}, 200), &refreshed)
	wait(refreshed.ID, "succeeded")
	// A real Host timer triggers the configured refresh while no UI is open.
	beforeReads := reads.Load()
	previousJob := refreshed.ID
	call("PUT", base+"/refresh", map[string]any{"action": "refresh", "everySeconds": 60, "paused": false}, 200)
	deadline := time.Now().Add(75 * time.Second)
	scheduledID := ""
	for time.Now().Before(deadline) {
		var all []struct {
			ID     string
			Action string
			Status string
		}
		json.Unmarshal(call("GET", base+"/action-runs", nil, 200), &all)
		if len(all) > 0 && all[0].Action == "refresh" && all[0].ID != previousJob {
			scheduledID = all[0].ID
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(time.Second):
		}
	}
	if scheduledID == "" {
		t.Fatal("Host timer did not trigger refresh")
	}
	wait(scheduledID, "succeeded")
	if reads.Load() <= beforeReads {
		t.Fatal("scheduled refresh did not read its connector")
	}
	call("PUT", base+"/refresh", map[string]any{"action": "refresh", "everySeconds": 60, "paused": true}, 200)
	slow.Store(true)
	json.Unmarshal(call("POST", base+"/refresh/run", map[string]string{"requestKey": "refresh-cancel"}, 200), &refreshed)
	wait(refreshed.ID, "running")
	call("POST", base+"/action-runs/"+refreshed.ID+"/cancel", nil, 200)
	wait(refreshed.ID, "cancelled")
	slow.Store(false)
	turn("Change travel heading.")
	json.Unmarshal(call("GET", base, nil, 200), &meta)
	if meta.Revision != 2 {
		t.Fatal("UI update failed")
	}
	call("POST", base+"/rollback", map[string]int64{"targetRevision": 1}, 200)
	json.Unmarshal(call("GET", base+"/data", nil, 200), &page)
	snapshot := call("POST", base+"/backups", nil, 200)
	var backup struct{ ID string }
	json.Unmarshal(snapshot, &backup)
	page.Value.Itinerary[0].Value["note"] = "Changed by user"
	call("PUT", base+"/data", map[string]any{"value": page.Value}, 200)
	json.Unmarshal(call("GET", base, nil, 200), &meta)
	call("POST", base+"/backups/"+backup.ID+"/restore", nil, 200)
	// Stop with a live job: recovery must not replay external work, even if its chat is reopened.
	slow.Store(true)
	json.Unmarshal(call("POST", base+"/refresh/run", map[string]string{"requestKey": "interrupt-on-restart"}, 200), &refreshed)
	wait(refreshed.ID, "running")
	var interrupted struct{ SessionID string }
	json.Unmarshal(call("GET", base+"/action-runs/"+refreshed.ID, nil, 200), &interrupted)
	if e = manager.Stop(ctx); e != nil {
		t.Fatal(e)
	}
	if e = manager.Ensure(ctx); e != nil {
		t.Fatal(e)
	}
	slow.Store(false)
	wait(refreshed.ID, "interrupted")
	beforeReopen := reads.Load()
	reopenCtx, closeReopen := context.WithTimeout(ctx, time.Second)
	reopen, _ := http.NewRequestWithContext(reopenCtx, "GET", server.URL+"/v1/sessions/"+interrupted.SessionID+"/stream?view=chat", nil)
	if res, e := server.Client().Do(reopen); e == nil {
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
	}
	closeReopen()
	if reads.Load() != beforeReopen {
		t.Fatal("opening interrupted action chat replayed its connector")
	}
	json.Unmarshal(call("GET", base+"/data", nil, 200), &page)
	if interrupted.SessionID != chat.SessionID {
		t.Fatal("space action did not reuse the original conversation")
	}
	turn("Continue original chat.")
	if reads.Load() != beforeReopen {
		t.Fatal("resuming the original chat replayed an interrupted action")
	}
	if page.Value.Itinerary[0].Value["note"] != "Pack passport" {
		t.Fatal("restore or Host recovery failed")
	}
	if posts.Load() != 1 {
		t.Fatal("external action replayed after restart")
	}
	t.Logf("Executed %d local model requests and %d connector reads with zero paid endpoints.", calls.Load(), reads.Load())
}
