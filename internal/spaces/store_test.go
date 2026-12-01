package spaces

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func testStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "spaces.sqlite")
	modules := filepath.Join(t.TempDir(), "node_modules")
	for name, source := range map[string]string{"react/index.js": "export default {createElement(){}}", "react-dom/client.js": "export const createRoot = () => ({render(){}})"} {
		path := filepath.Join(modules, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, e := Open(path, modules)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

const source = `import React from 'react'; import {space} from '@go-bot/spaces'; export default function App(){return <button onClick={()=>space.data.read()}>Hello</button>}`

func TestPublishDataAndRecovery(t *testing.T) {
	ctx := context.Background()
	s, path := testStore(t)
	v, e := s.Create(ctx, "Trip", "chat", "")
	if e != nil {
		t.Fatal(e)
	}
	d, e := s.WriteData(ctx, v.ID, Data{Value: json.RawMessage(`{"notes":"keep me"}`)})
	if e != nil {
		t.Fatal(e)
	}
	v, e = s.Publish(ctx, v.ID, source, "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Publish(ctx, v.ID, "not valid tsx{", ""); e == nil {
		t.Fatal("broken build published")
	}
	current, _ := s.Get(ctx, v.ID)
	if current.Revision != 1 {
		t.Fatal(current)
	}
	v, e = s.Publish(ctx, v.ID, source+"\n// revised", "")
	if e != nil {
		t.Fatal(e)
	}
	v, e = s.Rollback(ctx, v.ID, 1)
	if e != nil || v.Revision != 3 {
		t.Fatalf("rollback: %+v %v", v, e)
	}
	after, _ := s.ReadData(ctx, v.ID)
	if string(after.Value) != string(d.Value) || after.Revision != 1 {
		t.Fatalf("data overwritten: %+v", after)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := Open(path, s.Modules)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	list, e := reopened.List(ctx)
	if e != nil || len(list) != 1 || list[0].Revision != 3 {
		t.Fatalf("recovery %+v %v", list, e)
	}
	after, e = reopened.ReadData(ctx, v.ID)
	if e != nil || string(after.Value) != string(d.Value) {
		t.Fatalf("data recovery %+v %v", after, e)
	}
}
func TestDataSavesAndMetadataDoNotRequireVersions(t *testing.T) {
	ctx := context.Background()
	s, _ := testStore(t)
	v, _ := s.Create(ctx, "Trip", "", "")
	var winners atomic.Int32
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			raw, _ := json.Marshal(map[string]int{"writer": i})
			saved, e := s.WriteData(ctx, v.ID, Data{Value: raw})
			if e == nil && string(saved.Value) != string(raw) {
				t.Error("write returned another save's snapshot")
			}
			if e == nil {
				winners.Add(1)
			} else {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	if winners.Load() != 12 {
		t.Fatalf("%d writes accepted", winners.Load())
	}
	stale := v
	v.Hidden = true
	v, e := s.Update(ctx, v)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Update(ctx, stale); e != nil {
		t.Fatalf("direct metadata update: %v", e)
	}
	v.Archived = true
	v, e = s.Update(ctx, v)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ReadData(ctx, v.ID); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
	v.Archived = false
	if _, e = s.Update(ctx, v); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ReadData(ctx, v.ID); e != nil {
		t.Fatal(e)
	}
}
func TestCompilerBoundary(t *testing.T) {
	s, _ := testStore(t)
	ctx := context.Background()
	largeSource := source + "\n/*" + strings.Repeat("x", MaxSource-len(source)-5) + "*/"
	largeCSS := strings.Repeat(" ", MaxCSS)
	if _, e := Compile(ctx, largeSource, largeCSS, s.Modules); e != nil {
		t.Fatal("interface at the expanded limits was rejected", e)
	}
	for _, pair := range [][2]string{{largeSource + " ", ""}, {source, largeCSS + " "}} {
		if _, e := Compile(ctx, pair[0], pair[1], s.Modules); !errors.Is(e, ErrInvalid) {
			t.Fatal("oversized interface was accepted", e)
		}
	}
	for _, src := range []string{`import data from '/etc/passwd';export default ()=>data`, `import data from './private';export default ()=>data`, `import data from 'https://example.com/code';export default ()=>data`} {
		if _, e := Compile(ctx, src, "", s.Modules); e == nil {
			t.Fatalf("unexpected import allowed: %s", src)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e := Compile(cancelled, source, "", s.Modules); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if _, e := os.Stat(s.Modules); e != nil {
		t.Fatal("install frontend dependencies for compiler verification", e)
	}
}

func TestJSONDataLimitPreservesPreviousSave(t *testing.T) {
	s, _ := testStore(t)
	v, _ := s.Create(t.Context(), "JSON", "chat", "")
	raw := `{"text":"` + strings.Repeat("x", MaxData-len(`{"text":""}`)) + `"}`
	if len(raw) != 2<<20 {
		t.Fatal("wrong boundary fixture")
	}
	if _, e := s.WriteData(t.Context(), v.ID, Data{Value: json.RawMessage(raw)}); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{raw + " ", `null`, `[]`, `{broken}`} {
		if _, e := s.WriteData(t.Context(), v.ID, Data{Value: json.RawMessage(bad)}); !errors.Is(e, ErrInvalid) {
			t.Fatal("invalid/oversized data accepted", e)
		}
	}
	saved, e := s.ReadData(t.Context(), v.ID)
	if e != nil || string(saved.Value) != raw {
		t.Fatal("failed write altered saved JSON", e)
	}
}
