package spaces

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type State struct {
	Sequence        string     `json:"sequence"`
	DataUpdatedAt   string     `json:"dataUpdatedAt"`
	LatestActionRun *ActionRun `json:"latestActionRun,omitempty"`
	Refresh         *Refresh   `json:"refresh,omitempty"`
}

func (s *Store) State(ctx context.Context, id string) (State, error) {
	var state State
	v, e := s.Get(ctx, id)
	if e != nil {
		return state, e
	}
	var d Data
	e = s.db.QueryRowContext(ctx, "SELECT revision,updated_at FROM data WHERE space_id=? AND EXISTS(SELECT 1 FROM spaces WHERE id=? AND archived=0)", id, id).Scan(&d.Revision, &d.UpdatedAt)
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrNotFound
	}
	if e != nil {
		return state, e
	}
	runs, e := s.ActionRuns(ctx, id)
	if e != nil {
		return state, e
	}
	suffix := ""
	if len(runs) > 0 {
		state.LatestActionRun = &runs[0]
		suffix = runs[0].UpdatedAt + runs[0].Status
	}
	r, re := s.Refresh(ctx, id)
	if re == nil {
		state.Refresh = &r
	}
	state.Sequence = fmt.Sprintf("%d:%d:%s", v.Version, d.Revision, suffix)
	state.DataUpdatedAt = d.UpdatedAt
	return state, nil
}
