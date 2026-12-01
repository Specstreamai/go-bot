package integration

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"go-bot/internal/spaces"
)

// Reopen an unmodified snapshot of the production Host's actual data and HTML.
// Client interactions run on a disposable copy and never require a model call.
func TestSpaceSavedClient(t *testing.T) {
	directory, script := os.Getenv("SPACE_SAVED_EVAL_DIR"), os.Getenv("SPACE_SAVED_EVAL_SCRIPT")
	if directory == "" || script == "" {
		t.Skip("opt-in client checks for a real generated Space")
	}
	var run struct{ SpaceID, Spec string }
	b, err := os.ReadFile(filepath.Join(directory, "run.json"))
	if err != nil || json.Unmarshal(b, &run) != nil || run.SpaceID == "" {
		t.Fatal("read real generation manifest", err)
	}
	b, err = os.ReadFile(filepath.Join(directory, "host-spaces.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	database := filepath.Join(t.TempDir(), "spaces.sqlite")
	if err := os.WriteFile(database, b, 0600); err != nil {
		t.Fatal(err)
	}
	modules, err := filepath.Abs("../../frontend/node_modules")
	if err != nil {
		t.Fatal(err)
	}
	store, err := spaces.Open(database, modules)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var published spaces.Release
	candidateID := os.Getenv("SPACE_SAVED_EVAL_BUILD")
	if candidateID != "" {
		build, err := store.Build(t.Context(), run.SpaceID, candidateID)
		if err != nil {
			t.Fatal(err)
		}
		published.Source, published.CSS, published.HTML = build.Source, build.CSS, build.HTML
		if _, err := store.PublishBuild(t.Context(), run.SpaceID, candidateID); err != nil {
			t.Fatal("promote prepared build only in disposable client-test copy", err)
		}
	} else {
		b, err = os.ReadFile(filepath.Join(directory, "release.json"))
		if err != nil || json.Unmarshal(b, &published) != nil {
			t.Fatal("read actual published release", err)
		}
	}

	retained, err := store.Release(t.Context(), run.SpaceID, 0)
	if err != nil || retained.Source != published.Source || retained.CSS != published.CSS || retained.HTML != published.HTML {
		t.Fatal("Host snapshot does not match the actual final publication", err)
	}
	server := httptest.NewServer(store.Handler())
	defer server.Close()
	preview := httptest.NewServer(store.AgentPreviewHandler())
	defer preview.Close()
	output := filepath.Join(directory, "client-verified")
	if err := os.MkdirAll(output, 0700); err != nil {
		t.Fatal(err)
	}
	if candidateID != "" {
		b, _ := json.MarshalIndent(map[string]any{"modelPublished": false, "testOnlyPromotion": true, "buildId": candidateID, "release": retained}, "", "  ")
		os.WriteFile(filepath.Join(output, "candidate-promotion.json"), b, 0600)
	}

	cmd := exec.CommandContext(t.Context(), "node", script)
	cmd.Env = append(os.Environ(), "SPACES_BACKEND="+server.URL, "SPACES_PREVIEW_URL="+preview.URL+"/preview/"+run.SpaceID, "SPACES_ID="+run.SpaceID, "SPACE_DESIGN_EVAL_SPEC="+run.Spec, "SPACE_DESIGN_EVAL_OUTPUT="+output)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal("saved production Space client checks", err)
	}
}
