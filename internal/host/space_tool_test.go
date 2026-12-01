package host

import (
	"bytes"
	"context"
	"encoding/json"
	"go-bot/harness/attachments"
	"go-bot/harness/skills"
	"go-bot/harness/tools"
	"go-bot/internal/spaces"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConversationFileCanBeKeptInSpace(t *testing.T) {
	root := t.TempDir()
	files := attachments.FileStore{Root: root}
	content := []byte("Friday: family school trip")
	ref, err := files.SaveFile(t.Context(), bytes.NewReader(content), "school-notice.txt")
	if err != nil {
		t.Fatal(err)
	}
	// An Agent uses the existing attachment path to copy a file into its project.
	workspace := filepath.Join(root, "workspace")
	if err = os.MkdirAll(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(files.Path(ref))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(workspace, ref.Name), data, 0600); err != nil {
		t.Fatal(err)
	}
	store, err := spaces.Open(filepath.Join(root, "spaces", "spaces.sqlite"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	v, err := store.Create(t.Context(), "Family", "chat", "dashboard")
	if err != nil {
		t.Fatal(err)
	}
	tool := spaceTool{store: store, workspace: workspace, sessionID: "chat"}
	args, _ := json.Marshal(map[string]any{"operation": "import_asset", "id": v.ID, "sourcePath": ref.Name})
	result, err := tool.Execute(t.Context(), args)
	if err != nil {
		t.Fatal(err)
	}
	var asset spaces.Asset
	if json.Unmarshal([]byte(result), &asset) != nil || asset.ID == "" {
		t.Fatal(result)
	}
	if err = os.RemoveAll(workspace); err != nil {
		t.Fatal(err)
	}
	reply := httptest.NewRecorder()
	store.Handler().ServeHTTP(reply, httptest.NewRequest("GET", "/v1/spaces/"+v.ID+"/assets/"+asset.ID+"/content", nil))
	if reply.Code != 200 || !bytes.Equal(reply.Body.Bytes(), content) {
		t.Fatalf("resource depended on working copy: %d", reply.Code)
	}
}

func TestSpaceBuilderDiscoveryAndUserPreservation(t *testing.T) {
	home := filepath.Join(t.TempDir(), ".dsh")
	if e := os.MkdirAll(home, 0700); e != nil {
		t.Fatal(e)
	}
	if e := seedSpaceBuilder(home, ""); e != nil {
		t.Fatal(e)
	}
	registry := &skills.Registry{DSHHome: home}
	tool := tools.Skill{Registry: registry, Lookup: func() skills.Lookup { return skills.Lookup{} }}
	loaded, e := tool.Execute(context.Background(), json.RawMessage(`{"name":"space-builder"}`))
	if e != nil || !strings.Contains(loaded, "references/platform.md") {
		t.Fatalf("%s %v", loaded, e)
	}
	path := filepath.Join(home, "skills", "space-builder", "SKILL.md")
	os.WriteFile(path, []byte("user-owned"), 0600)
	if e = seedSpaceBuilder(home, ""); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(path)
	if string(b) != "user-owned" {
		t.Fatal("overwrote customization")
	}
}
func TestSpaceToolCreateAndWorkspaceBoundary(t *testing.T) {
	root := t.TempDir()
	s, e := spaces.Open(filepath.Join(root, "spaces.sqlite"), "")
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	workspace := filepath.Join(root, "work")
	os.Mkdir(workspace, 0700)
	tool := spaceTool{store: s, sessionID: "chat", workspace: workspace}
	result, e := tool.Execute(context.Background(), json.RawMessage(`{"operation":"create","title":"Trip","type":"travel"}`))
	if e != nil {
		t.Fatal(e)
	}
	var v spaces.Space
	json.Unmarshal([]byte(result), &v)
	if v.SessionID != "chat" || v.Type != "travel" {
		t.Fatal(result)
	}
	for _, change := range []struct{ fields, want string }{
		{`"title":"Weekend"`, "travel"},
		{`"type":"reading"`, "reading"},
	} {
		result, e = tool.Execute(t.Context(), json.RawMessage(`{"operation":"update","id":"`+v.ID+`",`+change.fields+`}`))
		if e != nil {
			t.Fatal(e)
		}
		if json.Unmarshal([]byte(result), &v) != nil || v.Type != change.want {
			t.Fatal(result)
		}
	}
	secret := filepath.Join(root, "private.tsx")
	os.WriteFile(secret, []byte("private"), 0600)
	os.Symlink(secret, filepath.Join(workspace, "escape.tsx"))
	for _, name := range []string{"../private.tsx", "escape.tsx", secret} {
		if _, e = tool.source(name); e == nil {
			t.Fatalf("source escaped workspace: %s", name)
		}
	}
}

func TestSpaceSourceExportDoesNotOverwriteOrEscape(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if e := os.Mkdir(workspace, 0700); e != nil {
		t.Fatal(e)
	}
	tool := spaceTool{workspace: workspace}
	if e := tool.exportSource("source.tsx", "original"); e != nil {
		t.Fatal(e)
	}
	if e := tool.exportSource("source.tsx", "replacement"); e == nil {
		t.Fatal("overwrote an existing file")
	}
	if e := os.Symlink(root, filepath.Join(workspace, "escape")); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"../outside.tsx", "escape/outside.tsx", filepath.Join(root, "outside.tsx")} {
		if e := tool.exportSource(name, "secret"); e == nil {
			t.Fatalf("export escaped workspace: %s", name)
		}
	}
	content, e := tool.source("source.tsx")
	if e != nil || content != "original" {
		t.Fatalf("%q %v", content, e)
	}
}

func TestInspectUsesGenericToolLimitsAndExportsFullSource(t *testing.T) {
	root := t.TempDir()
	modules := filepath.Join(root, "modules")
	for name, source := range map[string]string{"react/index.js": "export default {createElement(){}}", "react-dom/client.js": "export const createRoot=()=>({render(){}})"} {
		file := filepath.Join(modules, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	store, err := spaces.Open(filepath.Join(root, "spaces.sqlite"), modules)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	v, err := store.Create(t.Context(), "Large app", "chat", "")
	if err != nil {
		t.Fatal(err)
	}
	source := "export default function App(){return null}\n/*" + strings.Repeat("large interface source ", 30000) + "*/"
	if _, err := store.Publish(t.Context(), v.ID, source, ""); err != nil {
		t.Fatal(err)
	}
	tool := spaceTool{store: store, workspace: root, sessionID: "chat"}
	args, _ := json.Marshal(map[string]any{"operation": "inspect", "id": v.ID})
	text, err := tool.Execute(t.Context(), args)
	if err != nil {
		t.Fatal(err)
	}
	var inspection struct {
		Space   spaces.Space
		Release struct {
			Source   string
			Revision int64
		}
	}
	if json.Unmarshal([]byte(text), &inspection) != nil || inspection.Release.Source != source || inspection.Release.Revision != 1 || len(text) <= 24<<10 {
		t.Fatal("Space applied its retired private output cap", text)
	}
	args, _ = json.Marshal(map[string]any{"operation": "export_source", "id": v.ID, "sourcePath": "export.tsx"})
	if _, err := tool.Execute(t.Context(), args); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "export.tsx"))
	if err != nil || string(b) != source {
		t.Fatal("source export was truncated", err)
	}
	if loaded, err := tool.source("export.tsx"); err != nil || loaded != source {
		t.Fatal("tool file reader retained the old source limit", err)
	}
}

func TestSpaceJSONFileRoundTripAndReceipt(t *testing.T) {
	root := t.TempDir()
	store, err := spaces.Open(filepath.Join(root, "spaces.sqlite"), root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	v, err := store.Create(t.Context(), "JSON app", "chat", "")
	if err != nil {
		t.Fatal(err)
	}
	tool := spaceTool{store: store, workspace: root, sessionID: "chat"}
	execute := func(op string, fields map[string]any) string {
		t.Helper()
		fields["operation"], fields["id"] = op, v.ID
		b, _ := json.Marshal(fields)
		out, e := tool.Execute(t.Context(), b)
		if e != nil {
			t.Fatal(e)
		}
		return out
	}
	raw := `{"自由字段":"` + strings.Repeat("a", 60<<10) + `","nested":[true,null,{"x":2}]}`
	if err = os.WriteFile(filepath.Join(root, "input.json"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	receipt := execute("write_data", map[string]any{"dataPath": "input.json"})
	if !strings.Contains(receipt, `"saved":true`) || strings.Contains(receipt, strings.Repeat("a", 100)) {
		t.Fatal("write returned full data rather than receipt", receipt)
	}
	direct := execute("read_data", map[string]any{})
	if len(direct) <= 24<<10 || !strings.Contains(direct, strings.Repeat("a", 100)) {
		t.Fatal("private Space cap still active")
	}
	execute("read_data", map[string]any{"dataPath": "output.json"})
	out, err := os.ReadFile(filepath.Join(root, "output.json"))
	if err != nil || string(out) != raw {
		t.Fatal("JSON file truncated", err)
	}
	for _, args := range []map[string]any{{"operation": "records", "id": v.ID}, {"operation": "write_data", "id": v.ID, "dataPath": "input.json", "value": map[string]any{}}, {"operation": "write_data", "id": v.ID, "dataPath": "../outside.json"}} {
		b, _ := json.Marshal(args)
		if _, err = tool.Execute(t.Context(), b); err == nil {
			t.Fatal("invalid old/ambiguous/path operation accepted", args)
		}
	}
}
