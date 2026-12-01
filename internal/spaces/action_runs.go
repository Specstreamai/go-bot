package spaces

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"strings"
	"time"
)

type Action struct {
	Name       string `json:"name"`
	Version    int64  `json:"-"`
	Title      string `json:"title"`
	Prompt     string `json:"prompt"`
	Fields     Schema `json:"fields"`
	Background bool   `json:"background"`
}
type ActionRun struct {
	ID            string                     `json:"id"`
	SpaceID       string                     `json:"spaceId"`
	Action        string                     `json:"action"`
	ActionVersion int64                      `json:"-"`
	Definition    Action                     `json:"definition"`
	Args          map[string]json.RawMessage `json:"args"`
	Status        string                     `json:"status"`
	Result        json.RawMessage            `json:"result"`
	Error         string                     `json:"error,omitempty"`
	SessionID     string                     `json:"sessionId"`
	RequestKey    string                     `json:"requestKey"`
	CreatedAt     string                     `json:"createdAt"`
	UpdatedAt     string                     `json:"updatedAt"`
}
type Refresh struct {
	LastAttempt  string `json:"lastAttempt,omitempty"`
	LastSuccess  string `json:"lastSuccess,omitempty"`
	Error        string `json:"error,omitempty"`
	Action       string `json:"action"`
	EverySeconds int64  `json:"everySeconds"`
	Paused       bool   `json:"paused"`
	NextAt       string `json:"nextAt"`
}

const actionRunColumns = "id,space_id,action,action_version,definition,args,status,result,error,session_id,request_key,created_at,updated_at"

func scanActionRun(row interface{ Scan(...any) error }) (ActionRun, error) {
	var j ActionRun
	var def, args, result string
	e := row.Scan(&j.ID, &j.SpaceID, &j.Action, &j.ActionVersion, &def, &args, &j.Status, &result, &j.Error, &j.SessionID, &j.RequestKey, &j.CreatedAt, &j.UpdatedAt)
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrNotFound
	}
	if e == nil {
		if e = json.Unmarshal([]byte(def), &j.Definition); e == nil {
			e = json.Unmarshal([]byte(args), &j.Args)
		}
		j.Result = json.RawMessage(result)
	}
	return j, e
}
func (s *Store) DefineAction(ctx context.Context, id string, a Action) (Action, error) {
	if !namePattern.MatchString(a.Name) || strings.TrimSpace(a.Title) == "" || strings.TrimSpace(a.Prompt) == "" || len(a.Prompt) > 8000 || len(a.Title) > 200 {
		return a, ErrInvalid
	}
	if len(a.Fields) > 0 {
		if e := validateSchema(a.Fields); e != nil {
			return a, e
		}
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return a, e
	}
	defer tx.Rollback()
	if e = active(ctx, tx, id); e != nil {
		return a, e
	}
	var prior int64
	e = tx.QueryRowContext(ctx, "SELECT version FROM actions WHERE space_id=? AND name=?", id, a.Name).Scan(&prior)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return a, e
	}
	a.Version = prior + 1
	b, _ := json.Marshal(a)
	_, e = tx.ExecContext(ctx, "INSERT INTO actions VALUES(?,?,?,?) ON CONFLICT(space_id,name) DO UPDATE SET version=excluded.version,definition=excluded.definition", id, a.Name, a.Version, string(b))
	if e != nil {
		return a, e
	}
	return a, tx.Commit()
}
func (s *Store) Actions(ctx context.Context, id string) ([]Action, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT version,definition FROM actions WHERE space_id=? ORDER BY name", id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Action{}
	for rows.Next() {
		var raw string
		var a Action
		if e = rows.Scan(&a.Version, &raw); e != nil {
			return nil, e
		}
		if e = json.Unmarshal([]byte(raw), &a); e != nil {
			return nil, e
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
func (s *Store) Invoke(ctx context.Context, id, name, key string, args map[string]json.RawMessage, background bool) (ActionRun, error) {
	if len(key) == 0 || len(key) > 128 || !namePattern.MatchString(name) {
		return ActionRun{}, ErrInvalid
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return ActionRun{}, e
	}
	defer tx.Rollback()
	if e = active(ctx, tx, id); e != nil {
		return ActionRun{}, e
	}
	if args == nil {
		args = map[string]json.RawMessage{}
	}
	prior, e := scanActionRun(tx.QueryRowContext(ctx, "SELECT "+actionRunColumns+" FROM action_runs WHERE space_id=? AND request_key=?", id, key))
	if e == nil {
		p, _ := json.Marshal(prior.Args)
		b, _ := json.Marshal(args)
		if prior.Action != name || string(p) != string(b) {
			return ActionRun{}, ErrConflict
		}
		return prior, nil
	}
	if !errors.Is(e, ErrNotFound) {
		return ActionRun{}, e
	}
	if background && strings.HasPrefix(key, "refresh:") {
		var n int
		if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM refresh WHERE space_id=? AND action=? AND paused=0 AND next_at=?", id, name, strings.TrimPrefix(key, "refresh:")).Scan(&n); e != nil {
			return ActionRun{}, e
		}
		if n != 1 {
			return ActionRun{}, ErrConflict
		}
	}
	if background {
		var active int
		if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM action_runs WHERE space_id=? AND action=? AND status IN ('queued','running','awaiting_confirmation')", id, name).Scan(&active); e != nil {
			return ActionRun{}, e
		}
		if active > 0 {
			return ActionRun{}, ErrConflict
		}
	}
	var def string
	var actionVersion int64
	e = tx.QueryRowContext(ctx, "SELECT version,definition FROM actions WHERE space_id=? AND name=?", id, name).Scan(&actionVersion, &def)
	if errors.Is(e, sql.ErrNoRows) {
		return ActionRun{}, ErrNotFound
	}
	if e != nil {
		return ActionRun{}, e
	}
	var a Action
	if e = json.Unmarshal([]byte(def), &a); e != nil {
		return ActionRun{}, e
	}
	if args == nil {
		args = map[string]json.RawMessage{}
	}
	if e = validateValue(args, a.Fields); e != nil {
		return ActionRun{}, e
	}
	if background && !a.Background {
		return ActionRun{}, ErrInvalid
	}
	var sessionID string
	if e = tx.QueryRowContext(ctx, "SELECT session_id FROM spaces WHERE id=?", id).Scan(&sessionID); e != nil {
		return ActionRun{}, e
	}
	if sessionID == "" {
		return ActionRun{}, fmt.Errorf("%w: space has no originating chat", ErrInvalid)
	}
	state := "awaiting_confirmation"
	if background {
		state = "queued"
	}
	j := ActionRun{ID: uuid.NewString(), SpaceID: id, Action: name, ActionVersion: actionVersion, Definition: a, Args: args, Status: state, Result: json.RawMessage("null"), SessionID: sessionID, RequestKey: key, CreatedAt: now(), UpdatedAt: now()}
	b, _ := json.Marshal(args)
	_, e = tx.ExecContext(ctx, "INSERT INTO action_runs VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)", j.ID, id, name, actionVersion, def, string(b), state, "null", "", j.SessionID, key, j.CreatedAt, j.UpdatedAt)
	if e != nil {
		return j, e
	}
	if background {
		if _, e = tx.ExecContext(ctx, "INSERT INTO refresh_state VALUES(?,?,'','') ON CONFLICT(space_id) DO UPDATE SET last_attempt=excluded.last_attempt,error=''", id, j.CreatedAt); e != nil {
			return j, e
		}
	}
	return j, tx.Commit()
}
func (s *Store) ActionRun(ctx context.Context, id, key string) (ActionRun, error) {
	return scanActionRun(s.db.QueryRowContext(ctx, "SELECT "+actionRunColumns+" FROM action_runs WHERE space_id=? AND id=?", id, key))
}
func (s *Store) ActionRuns(ctx context.Context, id string) ([]ActionRun, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT "+actionRunColumns+" FROM action_runs WHERE (?='' OR space_id=?) ORDER BY created_at DESC LIMIT 100", id, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []ActionRun{}
	for rows.Next() {
		j, e := scanActionRun(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, j)
	}
	return out, rows.Err()
}
func (s *Store) Confirm(ctx context.Context, id, key string) (ActionRun, error) {
	res, e := s.db.ExecContext(ctx, "UPDATE action_runs SET status='queued',updated_at=? WHERE space_id=? AND id=? AND status='awaiting_confirmation' AND EXISTS(SELECT 1 FROM spaces WHERE id=? AND archived=0)", now(), id, key, id)
	if e != nil {
		return ActionRun{}, e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return ActionRun{}, ErrConflict
	}
	return s.ActionRun(ctx, id, key)
}
func (s *Store) Claim(ctx context.Context, j ActionRun) error {
	res, e := s.db.ExecContext(ctx, "UPDATE action_runs SET status='running',updated_at=? WHERE id=? AND status='queued' AND EXISTS(SELECT 1 FROM spaces WHERE id=? AND archived=0) AND EXISTS(SELECT 1 FROM actions WHERE space_id=? AND name=? AND version=?)", now(), j.ID, j.SpaceID, j.SpaceID, j.Action, j.ActionVersion)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return ErrConflict
	}
	return nil
}
func (s *Store) StageResult(ctx context.Context, id, key, sid string, value json.RawMessage) error {
	var obj map[string]json.RawMessage
	if json.Unmarshal(value, &obj) != nil || obj == nil || len(value) > 128<<10 {
		return ErrInvalid
	}
	res, e := s.db.ExecContext(ctx, "UPDATE action_runs SET result=?,updated_at=? WHERE space_id=? AND id=? AND session_id=? AND status='running'", string(value), now(), id, key, sid)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return ErrConflict
	}
	return nil
}
func (s *Store) EndActionRun(ctx context.Context, id, key, status, detail string) error {
	switch status {
	case "succeeded", "failed", "cancelled", "interrupted":
	default:
		return ErrInvalid
	}
	if len(detail) > 1000 {
		detail = detail[:1000]
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var action string
	if e = tx.QueryRowContext(ctx, "SELECT action FROM action_runs WHERE space_id=? AND id=?", id, key).Scan(&action); e != nil {
		return e
	}
	res, e := tx.ExecContext(ctx, "UPDATE action_runs SET status=?,error=?,updated_at=? WHERE space_id=? AND id=? AND status IN ('running','queued','awaiting_confirmation')", status, detail, now(), id, key)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		if status == "succeeded" {
			_, e = tx.ExecContext(ctx, "UPDATE refresh_state SET last_success=?,error='' WHERE space_id=? AND EXISTS(SELECT 1 FROM refresh WHERE space_id=? AND action=?)", now(), id, id, action)
		} else {
			_, e = tx.ExecContext(ctx, "UPDATE refresh_state SET error=? WHERE space_id=? AND EXISTS(SELECT 1 FROM refresh WHERE space_id=? AND action=?)", detail, id, id, action)
		}
		if e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (s *Store) SetRefresh(ctx context.Context, id string, r Refresh) (Refresh, error) {
	if r.EverySeconds < 60 || r.EverySeconds > 86400*30 || !namePattern.MatchString(r.Action) {
		return r, ErrInvalid
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return r, e
	}
	defer tx.Rollback()
	if e = active(ctx, tx, id); e != nil {
		return r, e
	}
	var raw string
	if e = tx.QueryRowContext(ctx, "SELECT definition FROM actions WHERE space_id=? AND name=?", id, r.Action).Scan(&raw); e != nil {
		return r, ErrNotFound
	}
	var a Action
	if json.Unmarshal([]byte(raw), &a) != nil || !a.Background || validateValue(map[string]json.RawMessage{}, a.Fields) != nil {
		return r, ErrInvalid
	}
	r.NextAt = time.Now().UTC().Add(time.Duration(r.EverySeconds) * time.Second).Format(timestampLayout)
	_, e = tx.ExecContext(ctx, "INSERT INTO refresh VALUES(?,?,?,?,?) ON CONFLICT(space_id) DO UPDATE SET action=excluded.action,every_seconds=excluded.every_seconds,paused=excluded.paused,next_at=excluded.next_at", id, r.Action, r.EverySeconds, r.Paused, r.NextAt)
	if e != nil {
		return r, e
	}
	if e = tx.Commit(); e != nil {
		return r, e
	}
	return s.Refresh(ctx, id)
}
func (s *Store) Refresh(ctx context.Context, id string) (Refresh, error) {
	var r Refresh
	e := s.db.QueryRowContext(ctx, "SELECT action,every_seconds,paused,next_at FROM refresh WHERE space_id=?", id).Scan(&r.Action, &r.EverySeconds, &r.Paused, &r.NextAt)
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrNotFound
	}
	if e == nil {
		stateErr := s.db.QueryRowContext(ctx, "SELECT last_attempt,last_success,error FROM refresh_state WHERE space_id=?", id).Scan(&r.LastAttempt, &r.LastSuccess, &r.Error)
		if stateErr != nil && !errors.Is(stateErr, sql.ErrNoRows) {
			return r, stateErr
		}
	}
	return r, e
}

// TerminalSessionActionRuns identifies only completed space inputs to remove on cold resume.
func (s *Store) TerminalSessionActionRuns(ctx context.Context, sid string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id FROM action_runs WHERE session_id=? AND status NOT IN ('queued','running','awaiting_confirmation')", sid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
