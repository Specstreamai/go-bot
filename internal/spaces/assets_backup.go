package spaces

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func (s *Store) ExportBackup(ctx context.Context, id, key string, w io.Writer) error {
	b, e := s.ReadBackup(ctx, id, key)
	if e != nil {
		return e
	}
	archive := zip.NewWriter(w)
	raw, e := json.Marshal(b.Snapshot)
	if e != nil {
		return e
	}
	manifest, e := archive.Create("manifest.json")
	if e != nil {
		return e
	}
	if _, e = manifest.Write(raw); e != nil {
		return e
	}
	for _, a := range b.Snapshot.Assets {
		if e = ctx.Err(); e != nil {
			return e
		}
		file, e := os.Open(s.assetFile(id, a.ID, "original"))
		if e != nil {
			return e
		}
		out, e := archive.CreateHeader(&zip.FileHeader{Name: "assets/" + a.ID + "/original", Method: zip.Store})
		if e == nil {
			_, e = io.Copy(out, file)
		}
		file.Close()
		if e != nil {
			return e
		}
	}
	return archive.Close()
}
func (s *Store) exportBackupHTTP(w http.ResponseWriter, r *http.Request) {
	id, key := r.PathValue("id"), r.PathValue("key")
	if _, e := s.ReadBackup(r.Context(), id, key); e != nil {
		respond(w, nil, e)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-backup.zip"`, id))
	w.Header().Set("Cache-Control", "no-store")
	// Once headers are sent, an interrupted stream is an incomplete ZIP, never JSON.
	if r.Method == http.MethodHead {
		return
	}
	if err := s.ExportBackup(r.Context(), id, key, w); err != nil {
		panic(http.ErrAbortHandler)
	}
}
func (s *Store) ImportBackupFile(ctx context.Context, id, workspace, path string) (Space, error) {
	if filepath.IsAbs(path) {
		var e error
		path, e = filepath.Rel(workspace, path)
		if e != nil {
			return Space{}, e
		}
	}
	root, e := os.OpenRoot(workspace)
	if e != nil {
		return Space{}, e
	}
	defer root.Close()
	f, e := root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if e != nil {
		return Space{}, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() {
		return Space{}, ErrInvalid
	}
	return s.ImportBackup(ctx, id, f, st.Size())
}
func (s *Store) ImportBackup(ctx context.Context, id string, input io.ReaderAt, size int64) (Space, error) {
	current, e := s.Get(ctx, id)
	if e != nil {
		return current, e
	}
	var count int
	if e = s.db.QueryRowContext(ctx, "SELECT count(*) FROM assets WHERE space_id=?", id).Scan(&count); e != nil {
		return current, e
	}
	if current.Archived || current.Revision != 0 || count != 0 {
		return current, fmt.Errorf("Import a portable backup into a new empty Space: %w", ErrConflict)
	}
	archive, e := zip.NewReader(input, size)
	if e != nil {
		return current, ErrInvalid
	}
	manifest, e := archive.Open("manifest.json")
	if e != nil {
		return current, ErrInvalid
	}
	raw, e := io.ReadAll(io.LimitReader(manifest, 16<<20+1))
	manifest.Close()
	if e != nil || len(raw) > 16<<20 {
		return current, ErrInvalid
	}
	var snap Snapshot
	if json.Unmarshal(raw, &snap) != nil || snap.Format != 1 || len(snap.Data.Value) > MaxData {
		return current, ErrInvalid
	}
	staged := []string{}
	committed := false
	defer func() {
		if !committed {
			for _, dir := range staged {
				os.RemoveAll(dir)
			}
		}
	}()
	for _, a := range snap.Assets {
		if !validID(a.ID) || a.Bytes > MaxAssetBytes || a.Bytes <= 0 {
			return current, ErrInvalid
		}
		dir := filepath.Dir(s.assetFile(id, a.ID, "original"))
		if e = os.MkdirAll(dir, 0700); e != nil {
			return current, e
		}
		staged = append(staged, dir)
		entry, e := archive.Open("assets/" + a.ID + "/original")
		if e != nil {
			return current, e
		}
		out, e := os.OpenFile(filepath.Join(dir, "original"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			entry.Close()
			return current, e
		}
		digest := sha256.New()
		n, copyErr := io.Copy(io.MultiWriter(out, digest), io.LimitReader(entry, MaxAssetBytes+1))
		e = errors.Join(copyErr, entry.Close(), out.Sync(), out.Close())
		if e != nil {
			return current, e
		}
		if n != a.Bytes || hex.EncodeToString(digest.Sum(nil)) != a.SHA256 {
			return current, ErrInvalid
		}
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return current, e
	}
	defer tx.Rollback()
	for _, a := range snap.Assets {
		status := "ready"
		if strings.HasPrefix(a.MIME, "video/") || (strings.HasPrefix(a.MIME, "image/") && a.MIME != "image/svg+xml") {
			status = "processing"
		}
		_, e = tx.ExecContext(ctx, "INSERT INTO assets("+assetColumns+") VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)", a.ID, id, a.Name, a.MIME, a.Bytes, a.SHA256, a.Width, a.Height, a.DurationMS, status, "", false, false, now())
		if e != nil {
			return current, e
		}
	}
	packed, e := compressJSON(snap.Data.Value)
	if e != nil {
		return current, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE data SET value=?,revision=revision+1,updated_at=? WHERE space_id=?", packed, now(), id); e != nil {
		return current, e
	}
	if snap.Release != nil {
		if _, e = commitRelease(ctx, tx, id, snap.Release.Source, snap.Release.CSS, snap.Release.HTML); e != nil {
			return current, e
		}
	}
	if e = tx.Commit(); e != nil {
		return current, e
	}
	committed = true
	s.wakeMedia()
	return s.Get(ctx, id)
}
