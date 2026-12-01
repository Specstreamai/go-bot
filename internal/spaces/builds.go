package spaces

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/google/uuid"
)

type Build struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Source    string `json:"source,omitempty"`
	CSS       string `json:"css,omitempty"`
	HTML      string `json:"html,omitempty"`
	Error     string `json:"error,omitempty"`
	CreatedAt string `json:"createdAt"`
}

func (s *Store) Prepare(ctx context.Context, id, source, css string) (Build, error) {
	return s.prepare(ctx, id, source, css, nil)
}
func (s *Store) prepare(ctx context.Context, id, source, css string, files *SourceFiles) (Build, error) {
	b := Build{ID: uuid.NewString(), Status: "ready", Source: source, CSS: css, CreatedAt: now()}
	v, e := s.Get(ctx, id)
	if e != nil {
		return b, e
	}
	if v.Archived {
		return b, ErrConflict
	}
	b.HTML, e = s.compile(ctx, id, source, css, files)
	if e != nil {
		b.Status = "failed"
		b.Error = e.Error()
		if len(b.Error) > 2000 {
			b.Error = b.Error[:2000]
		}
	}
	_, save := s.db.ExecContext(ctx, "INSERT INTO builds VALUES(?,?,?,?,?,?,?,?,?)", b.ID, id, 0, b.Status, source, css, b.HTML, b.Error, b.CreatedAt)
	return b, save
}
func (s *Store) Build(ctx context.Context, id, key string) (Build, error) {
	var b Build
	e := s.db.QueryRowContext(ctx, "SELECT id,status,source,css,html,error,created_at FROM builds WHERE space_id=? AND id=?", id, key).Scan(&b.ID, &b.Status, &b.Source, &b.CSS, &b.HTML, &b.Error, &b.CreatedAt)
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrNotFound
	}
	return b, e
}
func (s *Store) Builds(ctx context.Context, id string) ([]Build, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT id,status,error,created_at FROM builds WHERE space_id=? ORDER BY created_at DESC LIMIT 50", id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Build{}
	for rows.Next() {
		var b Build
		if e = rows.Scan(&b.ID, &b.Status, &b.Error, &b.CreatedAt); e != nil {
			return nil, e
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
func (s *Store) PublishBuild(ctx context.Context, id, key string) (Space, error) {
	b, e := s.Build(ctx, id, key)
	if e != nil {
		return Space{}, e
	}
	if b.Status != "ready" {
		return Space{}, ErrConflict
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Space{}, e
	}
	defer tx.Rollback()
	res, e := tx.ExecContext(ctx, "UPDATE builds SET status='published' WHERE id=? AND space_id=? AND status='ready'", key, id)
	if e != nil {
		return Space{}, e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return Space{}, ErrConflict
	}
	v, e := commitRelease(ctx, tx, id, b.Source, b.CSS, b.HTML)
	if e != nil {
		return v, e
	}
	if e = tx.Commit(); e != nil {
		return v, e
	}
	return s.Get(ctx, id)
}

func (s *Store) CancelBuild(ctx context.Context, id, key string) error {
	res, e := s.db.ExecContext(ctx, "UPDATE builds SET status='cancelled' WHERE id=? AND space_id=? AND status='ready'", key, id)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return ErrConflict
	}
	return nil
}
func (s *Store) Releases(ctx context.Context, id string) ([]Release, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT revision,created_at FROM releases WHERE space_id=? ORDER BY revision DESC LIMIT 100", id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Release{}
	for rows.Next() {
		var r Release
		if e = rows.Scan(&r.Revision, &r.CreatedAt); e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (s *Store) publishPrepared(ctx context.Context, id, source, css string) (Space, error) {
	b, e := s.Prepare(ctx, id, source, css)
	if e != nil {
		return Space{}, e
	}
	if b.Status != "ready" {
		return Space{}, fmt.Errorf("space_build_failed: %s", b.Error)
	}
	return s.PublishBuild(ctx, id, b.ID)
}
