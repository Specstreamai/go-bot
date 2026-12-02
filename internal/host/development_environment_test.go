package host

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSharedDevelopmentDependenciesUseStandardModuleResolution(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for native module resolution verification")
	}
	root, modules := t.TempDir(), t.TempDir()
	writeModule := func(base, name, value string) {
		t.Helper()
		dir := filepath.Join(base, name)
		os.MkdirAll(dir, 0700)
		os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"type":"module","exports":"./index.js"}`), 0600)
		os.WriteFile(filepath.Join(dir, "index.js"), []byte("export default '"+value+"'"), 0600)
	}
	writeModule(modules, "react", "shared React")
	writeModule(modules, "three", "shared Three")
	if err = seedDevelopmentDependencies(root, modules); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(root, "projectA")
	os.MkdirAll(project, 0700)
	os.WriteFile(filepath.Join(project, "main.mjs"), []byte(`import React from 'react';import Three from 'three';console.log(React+' / '+Three)`), 0600)
	run := func() string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), node, "main.mjs")
		cmd.Dir = project
		raw, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("normal ESM imports: %v %s", e, raw)
		}
		return strings.TrimSpace(string(raw))
	}
	if got := run(); got != "shared React / shared Three" {
		t.Fatal(got)
	}
	writeModule(filepath.Join(project, "node_modules"), "react", "project React")
	if err = seedDevelopmentDependencies(root, modules); err != nil {
		t.Fatal(err)
	}
	if got := run(); got != "project React / shared Three" {
		t.Fatal("project override did not take precedence", got)
	}
}
