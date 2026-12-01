package spaces

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSpaceJSONIsCompressedOnlyInSQLite(t *testing.T) {
	s, path := testStore(t)
	v, e := s.Create(t.Context(), "Reading", "chat", "")
	if e != nil {
		t.Fatal(e)
	}
	raw := json.RawMessage(`{"notes":[{"text":"` + strings.Repeat("读书笔记 / Reading note. ", 4000) + `"}],"free":{"a":null}}`)
	saved, e := s.WriteData(t.Context(), v.ID, Data{Value: raw})
	if e != nil || string(saved.Value) != string(raw) {
		t.Fatal("write changed JSON", e)
	}
	var packed []byte
	var kind string
	if e = s.db.QueryRow("SELECT typeof(value),value FROM data WHERE space_id=?", v.ID).Scan(&kind, &packed); e != nil || kind != "blob" || len(packed) >= len(raw) {
		t.Fatal("SQLite does not contain compressed bytes", kind, len(packed), e)
	}
	t.Logf("Synthetic reading JSON: %d bytes -> gzip %d bytes", len(raw), len(packed))
	backup, e := s.Backup(t.Context(), v.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.db.QueryRow("SELECT typeof(snapshot),snapshot FROM backups WHERE id=?", backup.ID).Scan(&kind, &packed); e != nil || kind != "blob" {
		t.Fatal("backup not compressed", kind, e)
	}
	exported, e := s.ReadBackup(t.Context(), v.ID, backup.ID)
	if e != nil || string(exported.Snapshot.Data.Value) != string(raw) {
		t.Fatal("backup export did not return normal JSON", e)
	}
	if _, e = s.WriteData(t.Context(), v.ID, Data{Value: json.RawMessage(`{"changed":true}`)}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Restore(t.Context(), v.ID, backup.ID); e != nil {
		t.Fatal(e)
	}
	s.Close()
	s, e = Open(path, s.Modules)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	got, e := s.ReadData(t.Context(), v.ID)
	if e != nil || string(got.Value) != string(raw) {
		t.Fatal("compressed restore/reopen lost data", e)
	}
	var tables int
	if e = s.db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name IN ('collections','records')").Scan(&tables); e != nil || tables != 0 {
		t.Fatal("retired business store still created", tables, e)
	}
}
