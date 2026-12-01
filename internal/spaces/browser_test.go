package spaces

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Opt-in browser/native checks use real installed React and Playwright, not model credentials.
func TestSpacesBrowser(t *testing.T) {
	if os.Getenv("RUN_SPACES_BROWSER") != "1" {
		t.Skip("set RUN_SPACES_BROWSER=1 after building clients and installing desktop test dependencies")
	}
	modules, _ := filepath.Abs("../../frontend/node_modules")
	s, e := Open(filepath.Join(t.TempDir(), "spaces.sqlite"), modules)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	source, e := os.ReadFile("testdata/checklist.tsx")
	if e != nil {
		t.Fatal(e)
	}
	v, e := s.Create(context.Background(), "Travel checklist", "", "")
	if e != nil {
		t.Fatal(e)
	}
	v, e = s.Publish(context.Background(), v.ID, string(source), "")
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(s.Handler())
	defer server.Close()
	script, _ := filepath.Abs("../../desktop/scripts/spaces-smoke.cjs")
	cmd := exec.CommandContext(t.Context(), "node", script)
	cmd.Env = append(os.Environ(), "SPACES_BACKEND="+server.URL, "SPACES_ID="+v.ID)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	e = cmd.Run()
	if e != nil {
		t.Fatalf("browser failed: %v", e)
	}
}

func TestSpacesTravelBrowser(t *testing.T) {
	if os.Getenv("RUN_SPACES_BROWSER") != "1" {
		t.Skip("opt-in real browser workflow, no paid model")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	modules, _ := filepath.Abs("../../frontend/node_modules")
	s, e := Open(filepath.Join(t.TempDir(), "spaces.sqlite"), modules)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	v, e := s.Create(ctx, "Family travel", "chat", "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.WriteData(ctx, v.ID, Data{Value: json.RawMessage(`{"itinerary":[{"id":"flight","value":{"title":"Flight","note":"Pack passport","status":"planned"}}]}`)}); e != nil {
		t.Fatal(e)
	}
	source, e := os.ReadFile("testdata/travel.tsx")
	if e != nil {
		t.Fatal(e)
	}
	if v, e = s.Publish(ctx, v.ID, string(source), ""); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Prepare(ctx, v.ID, strings.ReplaceAll(string(source), "My trip", "Preview trip"), ""); e != nil {
		t.Fatal(e)
	}
	for _, a := range []Action{{Name: "calendar", Title: "Add flight to calendar", Prompt: "Create one event in a synthetic calendar; no real service.", Fields: Schema{"recordId": {Type: "string", Required: true}}}, {Name: "refresh", Title: "Refresh itinerary", Prompt: "Read a synthetic itinerary and preserve personal notes.", Background: true, Fields: Schema{}}} {
		if _, e = s.DefineAction(ctx, v.ID, a); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = s.SetRefresh(ctx, v.ID, Refresh{Action: "refresh", EverySeconds: 3600, Paused: true}); e != nil {
		t.Fatal(e)
	}
	runner := &Executor{Store: s, Dispatch: func(ctx context.Context, j ActionRun) error {
		if j.Action == "refresh" {
			d, e := s.ReadData(ctx, j.SpaceID)
			if e != nil {
				return e
			}
			value := object(string(d.Value))
			var items []struct {
				ID    string                     `json:"id"`
				Value map[string]json.RawMessage `json:"value"`
			}
			if e = json.Unmarshal(value["itinerary"], &items); e != nil {
				return e
			}
			items[0].Value["title"] = json.RawMessage(`"Updated flight"`)
			items[0].Value["status"] = json.RawMessage(`"on-time"`)
			value["itinerary"], _ = json.Marshal(items)
			d.Value, _ = json.Marshal(value)
			if _, e = s.WriteData(ctx, j.SpaceID, d); e != nil {
				return e
			}
		}
		return s.StageResult(ctx, j.SpaceID, j.ID, j.SessionID, json.RawMessage(`{"verified":true,"synthetic":true}`))
	}, Observe: func(context.Context, ActionRun) (bool, bool, error) { return true, true, nil }}
	s.Executor = runner
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()
	defer func() {
		cancel()
		if e := <-done; e != nil {
			t.Error(e)
		}
	}()
	server := httptest.NewServer(s.Handler())
	defer server.Close()
	script, _ := filepath.Abs("../../desktop/scripts/spaces-smoke.cjs")
	if os.Getenv("SPACES_ANDROID") == "1" {
		script, _ = filepath.Abs("../../mobile/scripts/spaces-android-smoke.cjs")
	}
	cmd := exec.CommandContext(ctx, "node", script)
	cmd.Env = append(os.Environ(), "SPACES_BACKEND="+server.URL, "SPACES_ID="+v.ID, "SPACES_TRAVEL_FLOW=1")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if e = cmd.Run(); e != nil {
		t.Fatal(e)
	}
}

func TestSpacesChatCacheBrowser(t *testing.T) {
	if os.Getenv("RUN_SPACES_BROWSER") != "1" {
		t.Skip("opt-in real chat cache and browser test")
	}
	modules, _ := filepath.Abs("../../frontend/node_modules")
	s, e := Open(filepath.Join(t.TempDir(), "spaces.sqlite"), modules)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	v, e := s.Create(t.Context(), "Travel checklist", "10000000-0000-4000-8000-000000000001", "travel")
	if e != nil {
		t.Fatal(e)
	}
	src, e := os.ReadFile("testdata/checklist.tsx")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Publish(t.Context(), v.ID, string(src), ""); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(s.Handler())
	defer server.Close()
	script, _ := filepath.Abs("../../desktop/scripts/space-card-smoke.cjs")
	if os.Getenv("SPACES_NATIVE_MOBILE") == "1" {
		script, _ = filepath.Abs("../../mobile/scripts/space-card-android-smoke.cjs")
	}
	cmd := exec.CommandContext(t.Context(), "node", script)
	cmd.Env = append(os.Environ(), "SPACES_BACKEND="+server.URL, "SPACES_ID="+v.ID)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if e = cmd.Run(); e != nil {
		t.Fatal(e)
	}
}
