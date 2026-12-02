package spaces

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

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
