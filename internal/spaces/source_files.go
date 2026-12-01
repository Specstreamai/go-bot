package spaces

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type SourceFiles struct{ Root, Entry string }

func (s *Store) compile(ctx context.Context, id, source, css string, files *SourceFiles) (string, error) {
	if files == nil {
		return Compile(ctx, source, css, s.Modules)
	}
	return compileBundle(ctx, source, css, s.Modules, files.Root, files.Entry, func(ctx context.Context, name string, r io.Reader) (Asset, error) {
		return s.ImportAsset(ctx, id, name, r)
	})
}
func (s *Store) PrepareFiles(ctx context.Context, id, root, entry, css string) (Build, error) {
	if filepath.IsAbs(entry) {
		var e error
		entry, e = filepath.Rel(root, entry)
		if e != nil {
			return Build{}, e
		}
	}
	dir, e := os.OpenRoot(root)
	if e != nil {
		return Build{}, e
	}
	defer dir.Close()
	f, e := dir.OpenFile(entry, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if e != nil {
		return Build{}, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > MaxSource {
		return Build{}, ErrInvalid
	}
	raw, e := io.ReadAll(io.LimitReader(f, MaxSource+1))
	if e != nil || len(raw) > MaxSource {
		return Build{}, ErrInvalid
	}
	return s.prepare(ctx, id, string(raw), css, &SourceFiles{Root: root, Entry: entry})
}
func (s *Store) PublishFiles(ctx context.Context, id, root, entry, css string) (Space, error) {
	b, e := s.PrepareFiles(ctx, id, root, entry, css)
	if e != nil {
		return Space{}, e
	}
	if b.Status != "ready" {
		return Space{}, fmt.Errorf("space_build_failed: %s", b.Error)
	}
	return s.PublishBuild(ctx, id, b.ID)
}
func (s *Store) ExportResources(ctx context.Context, id, html, workspace, sourcePath string) error {
	m := Manifest(html)
	root, e := os.OpenRoot(workspace)
	if e != nil {
		return e
	}
	defer root.Close()
	if filepath.IsAbs(sourcePath) {
		sourcePath, e = filepath.Rel(workspace, sourcePath)
		if e != nil {
			return e
		}
	}
	write := func(relative string, reader io.Reader, expected string) error {
		target := filepath.Join(filepath.Dir(sourcePath), filepath.FromSlash(relative))
		if e := root.MkdirAll(filepath.Dir(target), 0700); e != nil {
			return e
		}
		if exists, e := root.OpenFile(target, os.O_RDONLY|syscall.O_NONBLOCK, 0); e == nil {
			h := sha256.New()
			_, copyErr := io.Copy(h, exists)
			exists.Close()
			if copyErr == nil && hex.EncodeToString(h.Sum(nil)) == expected {
				return nil
			}
			return fmt.Errorf("export would overwrite %s: %w", target, ErrConflict)
		}
		out, e := root.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, e = io.Copy(out, reader)
		return errors.Join(e, out.Sync(), out.Close())
	}
	for relative, key := range m.Assets {
		a, e := s.Asset(ctx, id, key)
		if e != nil {
			return e
		}
		f, e := os.Open(s.assetFile(id, key, "original"))
		if e != nil {
			return e
		}
		e = write(relative, f, a.SHA256)
		f.Close()
		if e != nil {
			return e
		}
	}
	for relative, text := range m.Styles {
		hash := sha256.Sum256([]byte(text))
		if e = write(relative, strings.NewReader(text), hex.EncodeToString(hash[:])); e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) ImportWorkspaceAsset(ctx context.Context, id, workspace, path string) (Asset, error) {
	if filepath.IsAbs(path) {
		var e error
		path, e = filepath.Rel(workspace, path)
		if e != nil {
			return Asset{}, e
		}
	}
	root, e := os.OpenRoot(workspace)
	if e != nil {
		return Asset{}, e
	}
	defer root.Close()
	f, e := root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if e != nil {
		return Asset{}, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() {
		return Asset{}, ErrInvalid
	}
	return s.ImportAsset(ctx, id, filepath.Base(path), f)
}
func (s *Store) ExportAsset(ctx context.Context, id, key, workspace, path string) error {
	if _, e := s.Asset(ctx, id, key); e != nil {
		return e
	}
	if filepath.IsAbs(path) {
		var e error
		path, e = filepath.Rel(workspace, path)
		if e != nil {
			return e
		}
	}
	root, e := os.OpenRoot(workspace)
	if e != nil {
		return e
	}
	defer root.Close()
	if e = root.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	out, e := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	f, e := os.Open(s.assetFile(id, key, "original"))
	if e != nil {
		out.Close()
		return e
	}
	defer f.Close()
	_, e = io.Copy(out, f)
	return errors.Join(e, out.Sync(), out.Close())
}
