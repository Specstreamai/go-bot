// Package spaces owns account-local applications. It has no Controller or Agent dependency.
package spaces

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go-bot/internal/durablefs"
	_ "modernc.org/sqlite"
)

var ErrConflict = errors.New("space_operation_unavailable")
var ErrInvalid = errors.New("invalid_space_request")
var ErrNotFound = errors.New("space_not_found")

const MaxData = 2 << 20

type Space struct {
	VisibleNow bool   `json:"visibleNow"`
	Version    int64  `json:"-"`
	ID         string `json:"id"`
	Title      string `json:"title"`
	Type       string `json:"type"`
	SessionID  string `json:"sessionId"`
	Revision   int64  `json:"revision"`
	Pinned     bool   `json:"pinned"`
	Hidden     bool   `json:"hidden"`
	Archived   bool   `json:"archived"`
	UpdatedAt  string `json:"updatedAt"`
}
type Data struct {
	Revision  int64           `json:"-"`
	Value     json.RawMessage `json:"value"`
	UpdatedAt string          `json:"updatedAt"`
}
type Release struct {
	Revision  int64  `json:"revision"`
	Source    string `json:"source"`
	CSS       string `json:"css"`
	HTML      string `json:"html"`
	CreatedAt string `json:"createdAt"`
}
type Store struct {
	executionMu sync.Mutex // Serializes dispatch handoff with explicit cancellation.
	db          *sql.DB
	Modules     string
	Executor    *Executor
	assetRoot   string
	mediaCancel context.CancelFunc
	mediaWake   chan struct{}
	mediaWG     sync.WaitGroup
}

func Open(path, modules string) (*Store, error) {
	if err := durablefs.EnsureDirectory(filepath.Dir(path)); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	// A rollback journal supports mounted storage without depending on WAL shared memory.
	_, err = db.Exec(`PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000; PRAGMA synchronous=FULL;
 CREATE TABLE IF NOT EXISTS spaces(id TEXT PRIMARY KEY, title TEXT NOT NULL, type TEXT NOT NULL DEFAULT 'other', session_id TEXT NOT NULL, revision INTEGER NOT NULL DEFAULT 0, version INTEGER NOT NULL DEFAULT 0, pinned INTEGER NOT NULL DEFAULT 1, hidden INTEGER NOT NULL DEFAULT 0, archived INTEGER NOT NULL DEFAULT 0, updated_at TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS releases(space_id TEXT NOT NULL REFERENCES spaces(id), revision INTEGER NOT NULL, source TEXT NOT NULL, css TEXT NOT NULL, html TEXT NOT NULL, created_at TEXT NOT NULL, PRIMARY KEY(space_id,revision));
 CREATE TABLE IF NOT EXISTS data(space_id TEXT PRIMARY KEY REFERENCES spaces(id), revision INTEGER NOT NULL, value BLOB NOT NULL, updated_at TEXT NOT NULL);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	if err = os.Chmod(path, 0600); err != nil {
		db.Close()
		return nil, err
	}
	if err := durablefs.SyncDirectory(filepath.Dir(path)); err != nil {
		db.Close()
		return nil, err
	}
	store := &Store{db: db, Modules: modules, assetRoot: filepath.Join(filepath.Dir(path), "assets"), mediaWake: make(chan struct{}, 1)}
	if err := store.initialize(); err != nil {
		db.Close()
		return nil, err
	}
	store.startMediaWorker()
	return store, nil
}
func (s *Store) Close() error { s.mediaCancel(); s.mediaWG.Wait(); return s.db.Close() }

const timestampLayout = "2006-01-02T15:04:05.000000000Z"

func now() string            { return time.Now().UTC().Format(timestampLayout) }
func validID(id string) bool { return uuid.Validate(id) == nil }
func scan(row interface{ Scan(...any) error }) (Space, error) {
	var v Space
	err := row.Scan(&v.ID, &v.Title, &v.Type, &v.SessionID, &v.Revision, &v.Version, &v.Pinned, &v.Hidden, &v.Archived, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return v, err
}

const columns = "id,title,type,session_id,revision,version,pinned,hidden,archived,updated_at"

func normalizeType(value string) string {
	switch value {
	case "dashboard", "travel", "shopping", "reading", "work", "finance", "health", "game":
		return value
	default:
		return "other"
	}
}

func (s *Store) Get(ctx context.Context, id string) (Space, error) {
	if !validID(id) {
		return Space{}, ErrNotFound
	}
	v, e := scan(s.db.QueryRowContext(ctx, "SELECT "+columns+" FROM spaces WHERE id=?", id))
	if e == nil {
		v.VisibleNow = s.Visible(ctx, id, time.Now())
	}
	return v, e
}
func (s *Store) List(ctx context.Context) ([]Space, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+columns+" FROM spaces ORDER BY pinned DESC,updated_at DESC,id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Space{}
	for rows.Next() {
		v, e := scan(rows)
		if e != nil {
			return nil, e
		}
		result = append(result, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range result {
		result[i].VisibleNow = s.Visible(ctx, result[i].ID, time.Now())
	}
	return result, nil
}
func (s *Store) Create(ctx context.Context, title, sid, spaceType string) (Space, error) {
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 200 || len(sid) > 128 {
		return Space{}, ErrInvalid
	}
	v := Space{ID: uuid.NewString(), Title: title, Type: normalizeType(spaceType), SessionID: sid, Pinned: true, UpdatedAt: now()}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return v, err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, "INSERT INTO spaces(id,title,type,session_id,updated_at) VALUES(?,?,?,?,?)", v.ID, v.Title, v.Type, v.SessionID, v.UpdatedAt)
	if err == nil {
		var empty []byte
		empty, err = compressJSON([]byte(`{}`))
		if err == nil {
			_, err = tx.ExecContext(ctx, "INSERT INTO data VALUES(?,0,?,?)", v.ID, empty, v.UpdatedAt)
		}
	}
	if err != nil {
		return v, err
	}
	return v, tx.Commit()
}
func (s *Store) Update(ctx context.Context, v Space) (Space, error) {
	v.Title = strings.TrimSpace(v.Title)
	v.Type = normalizeType(v.Type)
	if !validID(v.ID) || v.Title == "" || len(v.Title) > 200 {
		return v, ErrInvalid
	}
	res, err := s.db.ExecContext(ctx, "UPDATE spaces SET title=?,type=?,pinned=?,hidden=?,archived=?,updated_at=?,version=version+1 WHERE id=?", v.Title, v.Type, v.Pinned, v.Hidden, v.Archived, now(), v.ID)
	if err != nil {
		return v, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return v, ErrNotFound
	}
	return s.Get(ctx, v.ID)
}
func (s *Store) ReadData(ctx context.Context, id string) (Data, error) {
	var d Data
	var raw []byte
	err := s.db.QueryRowContext(ctx, "SELECT revision,value,updated_at FROM data WHERE space_id=? AND EXISTS(SELECT 1 FROM spaces WHERE id=? AND archived=0)", id, id).Scan(&d.Revision, &raw, &d.UpdatedAt)
	if err == nil {
		d.Value, err = decompressJSON(raw, MaxData)
	}
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return d, err
}
func (s *Store) WriteData(ctx context.Context, id string, d Data) (Data, error) {
	var obj map[string]json.RawMessage
	if len(d.Value) > MaxData || json.Unmarshal(d.Value, &obj) != nil || obj == nil {
		return Data{}, ErrInvalid
	}
	packed, err := compressJSON(d.Value)
	if err != nil {
		return Data{}, err
	}
	d.UpdatedAt = now()
	err = s.db.QueryRowContext(ctx, "UPDATE data SET revision=revision+1,value=?,updated_at=? WHERE space_id=? AND EXISTS(SELECT 1 FROM spaces WHERE id=? AND archived=0) RETURNING revision,updated_at", packed, d.UpdatedAt, id, id).Scan(&d.Revision, &d.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Data{}, ErrNotFound
	}
	return d, err
}
func (s *Store) Release(ctx context.Context, id string, revision int64) (Release, error) {
	var v Release
	query := "SELECT revision,source,css,html,created_at FROM releases WHERE space_id=? AND revision=?"
	if revision == 0 {
		query = "SELECT revision,source,css,html,created_at FROM releases WHERE space_id=? AND revision=(SELECT revision FROM spaces WHERE id=? AND archived=0)"
		err := s.db.QueryRowContext(ctx, query, id, id).Scan(&v.Revision, &v.Source, &v.CSS, &v.HTML, &v.CreatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNotFound
		}
		return v, err
	}
	err := s.db.QueryRowContext(ctx, query, id, revision).Scan(&v.Revision, &v.Source, &v.CSS, &v.HTML, &v.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return v, err
}
func (s *Store) Publish(ctx context.Context, id, source, css string) (Space, error) {
	return s.publishPrepared(ctx, id, source, css)
}
func (s *Store) Rollback(ctx context.Context, id string, target int64) (Space, error) {
	r, err := s.Release(ctx, id, target)
	if err != nil {
		return Space{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Space{}, err
	}
	defer tx.Rollback()
	v, err := commitRelease(ctx, tx, id, r.Source, r.CSS, r.HTML)
	if err != nil {
		return v, err
	}
	if err = tx.Commit(); err != nil {
		return v, err
	}
	return s.Get(ctx, id)
}
func commitRelease(ctx context.Context, tx *sql.Tx, id, source, css, html string) (Space, error) {
	v, err := scan(tx.QueryRowContext(ctx, "SELECT "+columns+" FROM spaces WHERE id=? AND archived=0", id))
	if err != nil {
		return v, err
	}
	at := now()
	if _, err = tx.ExecContext(ctx, "UPDATE spaces SET revision=revision+1,version=version+1,updated_at=? WHERE id=?", at, id); err != nil {
		return v, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO releases VALUES(?,?,?,?,?,?)", id, v.Revision+1, source, css, html, at); err != nil {
		return v, fmt.Errorf("publish: %w", err)
	}
	v.Revision++
	v.Version++
	v.UpdatedAt = at
	return v, nil
}
