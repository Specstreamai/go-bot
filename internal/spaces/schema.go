package spaces

func (s *Store) initialize() error {
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	_, e = tx.Exec(`
 CREATE TABLE IF NOT EXISTS assets(id TEXT NOT NULL,space_id TEXT NOT NULL REFERENCES spaces(id),name TEXT NOT NULL,mime TEXT NOT NULL,bytes INTEGER NOT NULL,sha256 TEXT NOT NULL,width INTEGER NOT NULL DEFAULT 0,height INTEGER NOT NULL DEFAULT 0,duration_ms INTEGER NOT NULL DEFAULT 0,status TEXT NOT NULL,error TEXT NOT NULL DEFAULT '',has_thumbnail INTEGER NOT NULL DEFAULT 0,has_playback INTEGER NOT NULL DEFAULT 0,created_at TEXT NOT NULL,PRIMARY KEY(space_id,id),UNIQUE(space_id,sha256));
 CREATE TABLE IF NOT EXISTS builds(id TEXT PRIMARY KEY,space_id TEXT NOT NULL REFERENCES spaces(id),base_revision INTEGER NOT NULL,status TEXT NOT NULL,source TEXT NOT NULL,css TEXT NOT NULL,html TEXT NOT NULL,error TEXT NOT NULL,created_at TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS actions(space_id TEXT NOT NULL REFERENCES spaces(id),name TEXT NOT NULL,version INTEGER NOT NULL,definition TEXT NOT NULL,PRIMARY KEY(space_id,name));
 CREATE TABLE IF NOT EXISTS action_runs(id TEXT PRIMARY KEY,space_id TEXT NOT NULL REFERENCES spaces(id),action TEXT NOT NULL,action_version INTEGER NOT NULL,definition TEXT NOT NULL,args TEXT NOT NULL,status TEXT NOT NULL,result TEXT NOT NULL,error TEXT NOT NULL,session_id TEXT NOT NULL,request_key TEXT NOT NULL,created_at TEXT NOT NULL,updated_at TEXT NOT NULL,UNIQUE(space_id,request_key));
 CREATE INDEX IF NOT EXISTS action_runs_session ON action_runs(session_id);
 CREATE TABLE IF NOT EXISTS refresh(space_id TEXT PRIMARY KEY REFERENCES spaces(id),action TEXT NOT NULL,every_seconds INTEGER NOT NULL,paused INTEGER NOT NULL,next_at TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS refresh_state(space_id TEXT PRIMARY KEY REFERENCES spaces(id),last_attempt TEXT NOT NULL,last_success TEXT NOT NULL,error TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS backups(id TEXT PRIMARY KEY,space_id TEXT NOT NULL REFERENCES spaces(id),snapshot BLOB NOT NULL,created_at TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS visibility(space_id TEXT PRIMARY KEY REFERENCES spaces(id),zone TEXT NOT NULL,weekdays TEXT NOT NULL,start_hour INTEGER NOT NULL,end_hour INTEGER NOT NULL);`)
	if e != nil {
		return e
	}
	return tx.Commit()
}
