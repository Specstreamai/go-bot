package spaces

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"time"
)

type Snapshot struct {
	Assets  []Asset  `json:"assets,omitempty"`
	Format  int      `json:"format"`
	SpaceID string   `json:"spaceId"`
	Data    Data     `json:"data"`
	Release *Release `json:"release,omitempty"`
}
type Backup struct {
	ID        string   `json:"id"`
	CreatedAt string   `json:"createdAt"`
	Snapshot  Snapshot `json:"snapshot,omitzero"`
}

func snapshot(ctx context.Context, tx *sql.Tx, id string) (Snapshot, error) {
	if e := active(ctx, tx, id); e != nil {
		return Snapshot{}, e
	}

	s := Snapshot{Format: 1, SpaceID: id}
	var packed []byte
	if e := tx.QueryRowContext(ctx, "SELECT revision,value,updated_at FROM data WHERE space_id=?", id).Scan(&s.Data.Revision, &packed, &s.Data.UpdatedAt); e != nil {
		return s, e
	}
	var decodeErr error
	s.Data.Value, decodeErr = decompressJSON(packed, MaxData)
	if decodeErr != nil {
		return s, decodeErr
	}
	var r Release
	e := tx.QueryRowContext(ctx, "SELECT revision,source,css,html,created_at FROM releases WHERE space_id=? AND revision=(SELECT revision FROM spaces WHERE id=?)", id, id).Scan(&r.Revision, &r.Source, &r.CSS, &r.HTML, &r.CreatedAt)
	if e == nil {
		s.Release = &r
	} else if !errors.Is(e, sql.ErrNoRows) {
		return s, e
	}
	rows, assetErr := tx.QueryContext(ctx, "SELECT "+assetColumns+" FROM assets WHERE space_id=? ORDER BY created_at,id", id)
	if assetErr != nil {
		return s, assetErr
	}
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			rows.Close()
			return s, err
		}
		s.Assets = append(s.Assets, a)
	}
	assetErr = errors.Join(rows.Err(), rows.Close())
	return s, assetErr
}
func saveBackup(ctx context.Context, tx *sql.Tx, snap Snapshot) (Backup, error) {
	b := Backup{ID: uuid.NewString(), CreatedAt: now(), Snapshot: snap}
	raw, e := json.Marshal(snap)
	if e != nil {
		return b, e
	}
	if len(raw) > 16<<20 {
		return b, ErrInvalid
	}
	packed, e := compressJSON(raw)
	if e != nil {
		return b, e
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO backups VALUES(?,?,?,?)", b.ID, snap.SpaceID, packed, b.CreatedAt)
	return b, e
}
func (s *Store) Backup(ctx context.Context, id string) (Backup, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Backup{}, e
	}
	defer tx.Rollback()
	snap, e := snapshot(ctx, tx, id)
	if e != nil {
		return Backup{}, e
	}
	b, e := saveBackup(ctx, tx, snap)
	if e != nil {
		return b, e
	}
	return b, tx.Commit()
}
func (s *Store) Backups(ctx context.Context, id string) ([]Backup, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT id,created_at FROM backups WHERE space_id=? ORDER BY created_at DESC LIMIT 50", id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Backup{}
	for rows.Next() {
		var b Backup
		if e = rows.Scan(&b.ID, &b.CreatedAt); e != nil {
			return nil, e
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
func (s *Store) Restore(ctx context.Context, id, key string) (Backup, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Backup{}, e
	}
	defer tx.Rollback()
	if e = active(ctx, tx, id); e != nil {
		return Backup{}, e
	}
	var n int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM action_runs WHERE space_id=? AND status IN ('queued','running')", id).Scan(&n); e != nil {
		return Backup{}, e
	}
	if n > 0 {
		return Backup{}, ErrConflict
	}
	var packed []byte
	if e = tx.QueryRowContext(ctx, "SELECT snapshot FROM backups WHERE space_id=? AND id=?", id, key).Scan(&packed); errors.Is(e, sql.ErrNoRows) {
		return Backup{}, ErrNotFound
	} else if e != nil {
		return Backup{}, e
	}
	raw, e := decompressJSON(packed, 16<<20)
	if e != nil {
		return Backup{}, e
	}
	var snap Snapshot
	if json.Unmarshal(raw, &snap) != nil || snap.Format != 1 || snap.SpaceID != id {
		return Backup{}, ErrInvalid
	}
	before, e := snapshot(ctx, tx, id)
	if e != nil {
		return Backup{}, e
	}
	saved, e := saveBackup(ctx, tx, before)
	if e != nil {
		return saved, e
	}
	res, e := tx.ExecContext(ctx, "UPDATE spaces SET version=version+1,revision=revision+?,updated_at=? WHERE id=?", boolInt(snap.Release != nil), now(), id)
	if e != nil {
		return saved, e
	}
	n64, _ := res.RowsAffected()
	if n64 != 1 {
		return saved, ErrConflict
	}
	if len(snap.Data.Value) > MaxData {
		return saved, ErrInvalid
	}
	packed, e = compressJSON(snap.Data.Value)
	if e != nil {
		return saved, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE data SET revision=revision+1,value=?,updated_at=? WHERE space_id=?", packed, now(), id); e != nil {
		return saved, e
	}
	if snap.Release != nil {
		r := snap.Release
		if _, e = tx.ExecContext(ctx, "INSERT INTO releases SELECT id,revision,?,?,?,? FROM spaces WHERE id=?", r.Source, r.CSS, r.HTML, now(), id); e != nil {
			return saved, e
		}
	}
	if _, e = tx.ExecContext(ctx, "UPDATE action_runs SET status='cancelled',error='Space restored from backup',updated_at=? WHERE space_id=? AND status='awaiting_confirmation'", now(), id); e != nil {
		return saved, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE refresh SET paused=1 WHERE space_id=?", id); e != nil {
		return saved, e
	}
	return saved, tx.Commit()
}
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

type Visibility struct {
	Zone      string `json:"zone"`
	Weekdays  []int  `json:"weekdays"`
	StartHour int    `json:"startHour"`
	EndHour   int    `json:"endHour"`
}

func (s *Store) SetVisibility(ctx context.Context, id string, v Visibility) (Visibility, error) {
	if _, e := time.LoadLocation(v.Zone); e != nil {
		return v, ErrInvalid
	}
	if len(v.Weekdays) == 0 || len(v.Weekdays) > 7 || v.StartHour < 0 || v.StartHour > 23 || v.EndHour <= v.StartHour || v.EndHour > 24 {
		return v, ErrInvalid
	}
	for _, day := range v.Weekdays {
		if day < 0 || day > 6 {
			return v, ErrInvalid
		}
	}
	if _, e := s.Get(ctx, id); e != nil {
		return v, e
	}
	b, _ := json.Marshal(v.Weekdays)
	_, e := s.db.ExecContext(ctx, "INSERT INTO visibility VALUES(?,?,?,?,?) ON CONFLICT(space_id) DO UPDATE SET zone=excluded.zone,weekdays=excluded.weekdays,start_hour=excluded.start_hour,end_hour=excluded.end_hour", id, v.Zone, string(b), v.StartHour, v.EndHour)
	return v, e
}
func (s *Store) Visible(ctx context.Context, id string, at time.Time) bool {
	var v Visibility
	var raw string
	e := s.db.QueryRowContext(ctx, "SELECT zone,weekdays,start_hour,end_hour FROM visibility WHERE space_id=?", id).Scan(&v.Zone, &raw, &v.StartHour, &v.EndHour)
	if errors.Is(e, sql.ErrNoRows) {
		return true
	}
	if e != nil {
		return false
	}
	loc, e := time.LoadLocation(v.Zone)
	if e != nil || json.Unmarshal([]byte(raw), &v.Weekdays) != nil {
		return false
	}
	local := at.In(loc)
	for _, day := range v.Weekdays {
		if int(local.Weekday()) == day && local.Hour() >= v.StartHour && local.Hour() < v.EndHour {
			return true
		}
	}
	return false
}

func (s *Store) ReadBackup(ctx context.Context, id, key string) (Backup, error) {
	var b Backup
	var packed []byte
	e := s.db.QueryRowContext(ctx, "SELECT id,created_at,snapshot FROM backups WHERE space_id=? AND id=?", id, key).Scan(&b.ID, &b.CreatedAt, &packed)
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrNotFound
	}
	if e == nil {
		var raw []byte
		raw, e = decompressJSON(packed, 16<<20)
		if e == nil {
			e = json.Unmarshal(raw, &b.Snapshot)
		}
	}
	return b, e
}
