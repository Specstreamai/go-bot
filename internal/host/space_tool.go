package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"go-bot/harness/agent"
	"go-bot/harness/assembly"
	sessionformat "go-bot/harness/session"
	"go-bot/internal/spaces"
)

// Space tools run within the ordinary Agent tool pipeline. Page bridges never expose this tool.
type spaceTool struct {
	store                *spaces.Store
	sessionID, workspace string
	previewBase          string
}

func newSpaceToolProvider(store *spaces.Store, previewBase string) assembly.NativePresetToolProvider {
	return func(_ context.Context, id assembly.NativeRuntimeIdentity, _ *sessionformat.LiveSession, _ assembly.Resources) ([]agent.Tool, error) {
		return []agent.Tool{spaceTool{store: store, sessionID: id.SessionID, workspace: id.Workspace, previewBase: previewBase}, showSpaceTool{store: store}}, nil
	}
}

type spaceArgs struct {
	DataPath       string             `json:"dataPath"`
	Action         *spaces.Action     `json:"action"`
	Refresh        *spaces.Refresh    `json:"refresh"`
	Visibility     *spaces.Visibility `json:"visibility"`
	Name           string             `json:"name"`
	BuildID        string             `json:"buildId"`
	RunID          string             `json:"runId"`
	BackupID       string             `json:"backupId"`
	RequestKey     string             `json:"requestKey"`
	AssetID        string             `json:"assetId"`
	Offset         int                `json:"offset"`
	Operation      string             `json:"operation"`
	ID             string             `json:"id"`
	Title          string             `json:"title"`
	Type           string             `json:"type"`
	TargetRevision int64              `json:"targetRevision"`
	SourcePath     string             `json:"sourcePath"`
	CSS            string             `json:"css"`
	Value          json.RawMessage    `json:"value"`
	Pinned         *bool              `json:"pinned"`
	Hidden         *bool              `json:"hidden"`
	Archived       *bool              `json:"archived"`
}

func (t spaceTool) Spec() agent.ToolSpec {
	return agent.ToolSpec{Name: "space", Description: "Create, inspect, publish and maintain persistent personal React/TypeScript spaces. Load the space-builder skill for building or editing. Publish reads a TSX workspace file and collects its relative media/CSS dependencies. Business data is one JSON object: read_data and write_data replace the whole value, with optional dataPath for workspace JSON files.", Parameters: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["operation"],"properties":{"operation":{"type":"string","enum":["list","create","inspect","publish","update","read_data","write_data","rollback","prepare","builds","publish_build","cancel_build","releases","define_action","actions","invoke_action","action_runs","complete_action_run","refresh","set_refresh","run_refresh","backups","backup","restore","set_visibility","export_source","preview","import_asset","export_asset","assets","import_backup"]},"id":{"type":"string"},"action":{"type":"object"},"refresh":{"type":"object"},"visibility":{"type":"object"},"name":{"type":"string"},"buildId":{"type":"string"},"runId":{"type":"string"},"backupId":{"type":"string"},"requestKey":{"type":"string"},"title":{"type":"string"},"type":{"type":"string","enum":["dashboard","travel","shopping","reading","work","finance","health","game","other"]},"targetRevision":{"type":"integer","minimum":1},"assetId":{"type":"string"},"offset":{"type":"integer","minimum":0},"sourcePath":{"type":"string"},"dataPath":{"type":"string"},"css":{"type":"string"},"value":{"type":"object"},"pinned":{"type":"boolean"},"hidden":{"type":"boolean"},"archived":{"type":"boolean"}}}`)}
}
func (t spaceTool) Validate(raw json.RawMessage) error {
	var a spaceArgs
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&a) != nil || decoder.Decode(new(any)) != io.EOF {
		return spaces.ErrInvalid
	}
	switch a.Operation {
	case "list":
		return nil
	case "create":
		if strings.TrimSpace(a.Title) == "" {
			return spaces.ErrInvalid
		}
		return nil
	case "import_backup", "import_asset", "export_asset", "assets", "inspect", "read_data", "write_data", "publish", "rollback", "update", "prepare", "builds", "publish_build", "cancel_build", "releases", "define_action", "actions", "invoke_action", "action_runs", "complete_action_run", "refresh", "set_refresh", "run_refresh", "backups", "backup", "restore", "set_visibility", "export_source", "preview":
		if uuid.Validate(a.ID) != nil {
			return spaces.ErrInvalid
		}
		if (a.Operation == "publish" || a.Operation == "prepare" || a.Operation == "import_asset" || a.Operation == "export_asset" || a.Operation == "import_backup") && a.SourcePath == "" {
			return spaces.ErrInvalid
		}
		if a.Operation == "export_asset" && uuid.Validate(a.AssetID) != nil {
			return spaces.ErrInvalid
		}
		if a.Operation == "rollback" && a.TargetRevision <= 0 {
			return spaces.ErrInvalid
		}
		if a.Operation == "preview" && a.BuildID != "" && uuid.Validate(a.BuildID) != nil {
			return spaces.ErrInvalid
		}
		if a.Operation == "write_data" && ((len(a.Value) == 0) == (a.DataPath == "")) {
			return spaces.ErrInvalid
		}
		return nil
	}
	return spaces.ErrInvalid
}
func (t spaceTool) Execute(ctx context.Context, raw json.RawMessage) (string, error) {
	if e := t.Validate(raw); e != nil {
		return "", e
	}
	var a spaceArgs
	json.Unmarshal(raw, &a)
	var v any
	var err error
	switch a.Operation {
	case "list":
		v, err = t.store.List(ctx)
	case "create":
		v, err = t.store.Create(ctx, a.Title, t.sessionID, a.Type)
	case "inspect":
		var m spaces.Space
		m, err = t.store.Get(ctx, a.ID)
		if err == nil {
			release, re := t.store.Release(ctx, a.ID, 0)
			data, de := t.store.ReadData(ctx, a.ID)
			if re != nil && !errors.Is(re, spaces.ErrNotFound) {
				return "", re
			}
			if de != nil && !errors.Is(de, spaces.ErrNotFound) {
				return "", de
			}
			activeRelease := map[string]any{"assets": spaces.Manifest(release.HTML).Assets, "revision": release.Revision, "source": release.Source, "css": release.CSS, "createdAt": release.CreatedAt}
			inspection := map[string]any{"space": m, "release": activeRelease, "data": data, "releaseAvailable": re == nil, "dataAvailable": de == nil}
			v = inspection
		}
	case "preview":
		if t.previewBase == "" {
			return "", errors.New("Agent browser preview is unavailable in this runtime")
		}
		var metadata spaces.Space
		metadata, err = t.store.Get(ctx, a.ID)
		if err == nil && metadata.Archived {
			err = spaces.ErrNotFound
		}
		if err == nil {
			if a.BuildID != "" {
				var build spaces.Build
				build, err = t.store.Build(ctx, a.ID, a.BuildID)
				if err == nil && build.Status != "ready" {
					err = spaces.ErrInvalid
				}
			} else {
				_, err = t.store.Release(ctx, a.ID, 0)
			}
		}
		if err == nil {
			previewURL := t.previewBase + "/preview/" + a.ID
			if a.BuildID != "" {
				previewURL += "?buildId=" + a.BuildID
			}
			v = map[string]any{"url": previewURL, "readOnly": true, "viewport": map[string]int{"width": 390, "height": 844}, "hint": "Open this Host-local URL with the available browser, use a phone viewport and capture the actual interface. This is read-only and does not approve actions. It is not a public or cross-device URL."}
		}
	case "publish", "prepare":
		_, err = t.source(a.SourcePath)
		if err == nil {
			if a.Operation == "prepare" {
				var candidate spaces.Build
				candidate, err = t.store.PrepareFiles(ctx, a.ID, t.workspace, a.SourcePath, a.CSS)
				candidate.Source = ""
				candidate.HTML = ""
				candidate.CSS = ""
				v = candidate
			} else {
				v, err = t.store.PublishFiles(ctx, a.ID, t.workspace, a.SourcePath, a.CSS)
			}
		}
	case "builds":
		v, err = t.store.Builds(ctx, a.ID)
	case "publish_build":
		v, err = t.store.PublishBuild(ctx, a.ID, a.BuildID)
	case "cancel_build":
		err = t.store.CancelBuild(ctx, a.ID, a.BuildID)
		v = map[string]bool{"cancelled": err == nil}
	case "releases":
		v, err = t.store.Releases(ctx, a.ID)
	case "define_action":
		if a.Action == nil {
			return "", spaces.ErrInvalid
		}
		v, err = t.store.DefineAction(ctx, a.ID, *a.Action)
	case "actions":
		v, err = t.store.Actions(ctx, a.ID)
	case "invoke_action":
		var args map[string]json.RawMessage
		if len(a.Value) > 0 {
			if err = json.Unmarshal(a.Value, &args); err != nil {
				return "", err
			}
		}
		v, err = t.store.Invoke(ctx, a.ID, a.Name, a.RequestKey, args, false)
	case "action_runs":
		if a.RunID != "" {
			v, err = t.store.ActionRun(ctx, a.ID, a.RunID)
		} else {
			var list []spaces.ActionRun
			list, err = t.store.ActionRuns(ctx, a.ID)
			summaries := []map[string]any{}
			for _, j := range list {
				summaries = append(summaries, map[string]any{"id": j.ID, "action": j.Action, "status": j.Status, "sessionId": j.SessionID, "error": j.Error, "updatedAt": j.UpdatedAt})
			}
			v = summaries
		}
	case "complete_action_run":
		err = t.store.StageResult(ctx, a.ID, a.RunID, t.sessionID, a.Value)
		v = map[string]bool{"resultStaged": err == nil}
	case "refresh":
		v, err = t.store.Refresh(ctx, a.ID)
	case "set_refresh":
		if a.Refresh == nil {
			return "", spaces.ErrInvalid
		}
		v, err = t.store.SetRefresh(ctx, a.ID, *a.Refresh)
	case "run_refresh":
		v, err = t.store.RunRefresh(ctx, a.ID, a.RequestKey)
	case "backups":
		v, err = t.store.Backups(ctx, a.ID)
	case "backup":
		var b spaces.Backup
		b, err = t.store.Backup(ctx, a.ID)
		v = map[string]any{"id": b.ID, "createdAt": b.CreatedAt}
	case "restore":
		var b spaces.Backup
		b, err = t.store.Restore(ctx, a.ID, a.BackupID)
		v = map[string]any{"recoveryBackupId": b.ID, "createdAt": b.CreatedAt}
	case "import_backup":
		v, err = t.store.ImportBackupFile(ctx, a.ID, t.workspace, a.SourcePath)
	case "import_asset":
		v, err = t.store.ImportWorkspaceAsset(ctx, a.ID, t.workspace, a.SourcePath)
	case "export_asset":
		err = t.store.ExportAsset(ctx, a.ID, a.AssetID, t.workspace, a.SourcePath)
		v = map[string]any{"sourcePath": a.SourcePath}
	case "assets":
		v, err = t.store.Assets(ctx, a.ID, a.Offset)
	case "export_source":
		var r spaces.Release
		r, err = t.store.Release(ctx, a.ID, 0)
		if err == nil {
			err = t.exportSource(a.SourcePath, r.Source)
			if err == nil {
				err = t.store.ExportResources(ctx, a.ID, r.HTML, t.workspace, a.SourcePath)
			}
			v = map[string]any{"sourcePath": a.SourcePath, "revision": r.Revision}
		}
	case "set_visibility":
		if a.Visibility == nil {
			return "", spaces.ErrInvalid
		}
		v, err = t.store.SetVisibility(ctx, a.ID, *a.Visibility)

	case "rollback":
		if a.TargetRevision <= 0 {
			return "", spaces.ErrInvalid
		}
		v, err = t.store.Rollback(ctx, a.ID, a.TargetRevision)
	case "read_data":
		var data spaces.Data
		data, err = t.store.ReadData(ctx, a.ID)
		if err == nil && a.DataPath != "" {
			err = t.exportSource(a.DataPath, string(data.Value))
			v = map[string]any{"dataPath": a.DataPath, "bytes": len(data.Value), "updatedAt": data.UpdatedAt}
		} else {
			v = data
		}
	case "write_data":
		value := a.Value
		if a.DataPath != "" {
			var raw string
			raw, err = t.workspaceFile(a.DataPath, spaces.MaxData, "JSON data")
			value = json.RawMessage(raw)
		}
		if err == nil {
			var saved spaces.Data
			saved, err = t.store.WriteData(ctx, a.ID, spaces.Data{Value: value})
			v = map[string]any{"saved": err == nil, "bytes": len(saved.Value), "updatedAt": saved.UpdatedAt}
		}
	case "update":
		var m spaces.Space
		m, err = t.store.Get(ctx, a.ID)
		if err == nil {
			if a.Title != "" {
				m.Title = a.Title
			}
			if a.Type != "" {
				m.Type = a.Type
			}
			if a.Pinned != nil {
				m.Pinned = *a.Pinned
			}
			if a.Hidden != nil {
				m.Hidden = *a.Hidden
			}
			if a.Archived != nil {
				m.Archived = *a.Archived
			}
			v, err = t.store.Update(ctx, m)
		}
	}
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(v)

	return string(b), err
}
func (t spaceTool) source(name string) (string, error) {
	return t.workspaceFile(name, spaces.MaxSource, "TSX source")
}
func (t spaceTool) workspaceFile(name string, limit int64, kind string) (string, error) {
	if name == "" {
		return "", spaces.ErrInvalid
	}
	if filepath.IsAbs(name) {
		var e error
		name, e = filepath.Rel(t.workspace, name)
		if e != nil {
			return "", e
		}
	}
	root, err := os.OpenRoot(t.workspace)
	if err != nil {
		return "", err
	}
	defer root.Close()
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return "", fmt.Errorf("space %s must be a regular workspace file under %d bytes", kind, limit)
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(b)) > limit {
		return "", spaces.ErrInvalid
	}
	return string(b), err
}

func (t spaceTool) exportSource(name, source string) error {
	if name == "" {
		return spaces.ErrInvalid
	}
	if filepath.IsAbs(name) {
		var err error
		name, err = filepath.Rel(t.workspace, name)
		if err != nil {
			return err
		}
	}
	root, err := os.OpenRoot(t.workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, write := f.WriteString(source)
	return errors.Join(write, f.Sync(), f.Close())
}
