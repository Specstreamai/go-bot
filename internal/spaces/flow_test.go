package spaces

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func object(raw string) map[string]json.RawMessage {
	var v map[string]json.RawMessage
	if e := json.Unmarshal([]byte(raw), &v); e != nil {
		panic(e)
	}
	return v
}
func TestJSONReplacement(t *testing.T) {
	ctx := t.Context()
	s, _ := testStore(t)
	v, _ := s.Create(ctx, "Trip", "")
	initial := json.RawMessage(`{"itinerary":[{"id":"flight","note":"Keep this"}],"settings":{"dense":false},"free":null}`)
	if _, e := s.WriteData(ctx, v.ID, Data{Value: initial}); e != nil {
		t.Fatal(e)
	}
	changed := json.RawMessage(`{"reading":{"books":[1,true,null]},"settings":"now a string"}`)
	saved, e := s.WriteData(ctx, v.ID, Data{Value: changed})
	if e != nil || string(saved.Value) != string(changed) {
		t.Fatal(saved, e)
	}
	if _, ok := object(string(saved.Value))["itinerary"]; ok {
		t.Fatal("whole write retained omitted fields")
	}
	if _, e = s.WriteData(ctx, v.ID, Data{Value: json.RawMessage(`{}`)}); e != nil {
		t.Fatal(e)
	}
	got, _ := s.ReadData(ctx, v.ID)
	if string(got.Value) != "{}" {
		t.Fatal("empty object did not clear data")
	}
}
func TestVisibilityIsNotRefresh(t *testing.T) {
	ctx := context.Background()
	s, _ := testStore(t)
	v, _ := s.Create(ctx, "Trip", "")
	_, e := s.SetVisibility(ctx, v.ID, Visibility{Zone: "Asia/Shanghai", Weekdays: []int{1}, StartHour: 9, EndHour: 18})
	if e != nil {
		t.Fatal(e)
	}
	if !s.Visible(ctx, v.ID, time.Date(2026, 11, 30, 2, 0, 0, 0, time.UTC)) || s.Visible(ctx, v.ID, time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)) {
		t.Fatal("timezone/weekday visibility mismatch")
	}
}
