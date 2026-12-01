package spaces

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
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
func TestJSONReplacementAndBackup(t *testing.T) {
	ctx := t.Context()
	s, _ := testStore(t)
	v, _ := s.Create(ctx, "Trip", "chat", "")
	initial := json.RawMessage(`{"itinerary":[{"id":"flight","note":"Keep this"}],"settings":{"dense":false},"free":null}`)
	if _, e := s.WriteData(ctx, v.ID, Data{Value: initial}); e != nil {
		t.Fatal(e)
	}
	b, e := s.Backup(ctx, v.ID)
	if e != nil {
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
	if _, e = s.Restore(ctx, v.ID, b.ID); e != nil {
		t.Fatal(e)
	}
	got, e := s.ReadData(ctx, v.ID)
	if e != nil || string(got.Value) != string(initial) {
		t.Fatal(got, e)
	}
	if _, e = s.WriteData(ctx, v.ID, Data{Value: json.RawMessage(`{}`)}); e != nil {
		t.Fatal(e)
	}
	got, _ = s.ReadData(ctx, v.ID)
	if string(got.Value) != "{}" {
		t.Fatal("empty object did not clear data")
	}
}
func TestBuildCandidateDoesNotPublishAndPreviewIsReadOnly(t *testing.T) {
	ctx := context.Background()
	s, _ := testStore(t)
	v, _ := s.Create(ctx, "Trip", "chat", "")
	b, e := s.Prepare(ctx, v.ID, "broken {", "")
	if e != nil || b.Status != "failed" || b.Error == "" {
		t.Fatalf("%+v %v", b, e)
	}
	b, e = s.Prepare(ctx, v.ID, source, "")
	if e != nil || b.Status != "ready" {
		t.Fatalf("%+v %v", b, e)
	}
	current, _ := s.Get(ctx, v.ID)
	if current.Revision != 0 {
		t.Fatal("candidate was published")
	}
	if _, e = s.PublishBuild(ctx, v.ID, b.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.PublishBuild(ctx, v.ID, b.ID); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
}
func TestActionsConfirmationRetryAndRefresh(t *testing.T) {
	ctx := context.Background()
	s, _ := testStore(t)
	v, _ := s.Create(ctx, "Trip", "chat", "")
	a, e := s.DefineAction(ctx, v.ID, Action{Name: "sync", Title: "Sync calendar", Prompt: "Read the synthetic calendar.", Fields: Schema{}, Background: true})
	if e != nil {
		t.Fatal(e)
	}
	j, e := s.Invoke(ctx, v.ID, a.Name, "first", nil, false)
	if e != nil || j.Status != "awaiting_confirmation" {
		t.Fatalf("%+v %v", j, e)
	}
	again, e := s.Invoke(ctx, v.ID, a.Name, "first", nil, false)
	if e != nil || again.ID != j.ID {
		t.Fatalf("idempotency %+v %v", again, e)
	}
	calls := 0
	runner := Executor{Store: s, Dispatch: func(ctx context.Context, j ActionRun) error {
		calls++
		return s.StageResult(ctx, j.SpaceID, j.ID, j.SessionID, json.RawMessage(`{"event":"fixture"}`))
	}, Observe: func(context.Context, ActionRun) (bool, bool, error) { return true, true, nil }}
	if e = runner.Tick(ctx, time.Now()); e != nil || calls != 0 {
		t.Fatal("action executed before confirmation", e)
	}
	if _, e = s.Confirm(ctx, v.ID, j.ID); e != nil {
		t.Fatal(e)
	}
	if e = runner.Tick(ctx, time.Now()); e != nil {
		t.Fatal(e)
	}
	if e = runner.Tick(ctx, time.Now()); e != nil {
		t.Fatal(e)
	}
	j, e = s.ActionRun(ctx, v.ID, j.ID)
	if e != nil || j.Status != "succeeded" || calls != 1 {
		t.Fatalf("%+v %d %v", j, calls, e)
	}
	if _, e = s.SetRefresh(ctx, v.ID, Refresh{Action: a.Name, EverySeconds: 60}); e != nil {
		t.Fatal(e)
	}
	at := time.Now().UTC().Add(5 * time.Minute)
	if e = runner.Tick(ctx, at); e != nil {
		t.Fatal(e)
	}
	runs, _ := s.ActionRuns(ctx, v.ID)
	if len(runs) != 2 {
		t.Fatal(runs)
	}
	r, _ := s.Refresh(ctx, v.ID)
	next, _ := time.Parse(time.RFC3339Nano, r.NextAt)
	if !next.After(at) {
		t.Fatal("missed refresh cycles replayed")
	}
	if e = runner.Tick(ctx, at); e != nil {
		t.Fatal(e)
	}
	if _, e = s.SetRefresh(ctx, v.ID, Refresh{Action: a.Name, EverySeconds: 60, Paused: true}); e != nil {
		t.Fatal(e)
	}
	callsBefore := calls
	if e = runner.Tick(ctx, at.Add(time.Hour)); e != nil || calls != callsBefore {
		t.Fatal("paused refresh executed", e)
	}
	j, e = s.Invoke(ctx, v.ID, a.Name, "failure", nil, false)
	if e != nil {
		t.Fatal(e)
	}
	s.Confirm(ctx, v.ID, j.ID)
	runner.Dispatch = func(context.Context, ActionRun) error { return errors.New("fixture failure") }
	runner.Tick(ctx, time.Now())
	j, _ = s.ActionRun(ctx, v.ID, j.ID)
	if j.Status != "failed" {
		t.Fatal(j)
	}
	retry, e := s.RetryActionRun(ctx, v.ID, j.ID, "explicit")
	if e != nil || retry.Status != "awaiting_confirmation" {
		t.Fatalf("%+v %v", retry, e)
	}
	s.CancelActionRun(ctx, v.ID, retry.ID)
}
func TestVisibilityIsNotRefresh(t *testing.T) {
	ctx := context.Background()
	s, _ := testStore(t)
	v, _ := s.Create(ctx, "Trip", "chat", "")
	_, e := s.SetVisibility(ctx, v.ID, Visibility{Zone: "Asia/Shanghai", Weekdays: []int{1}, StartHour: 9, EndHour: 18})
	if e != nil {
		t.Fatal(e)
	}
	if !s.Visible(ctx, v.ID, time.Date(2026, 11, 30, 2, 0, 0, 0, time.UTC)) || s.Visible(ctx, v.ID, time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)) {
		t.Fatal("timezone/weekday visibility mismatch")
	}
}

func TestRefreshPauseRejectsAStaleScheduledTrigger(t *testing.T) {
	ctx := context.Background()
	s, _ := testStore(t)
	v, e := s.Create(ctx, "Trip", "chat", "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.DefineAction(ctx, v.ID, Action{Name: "sync", Title: "Sync", Prompt: "Read source", Background: true}); e != nil {
		t.Fatal(e)
	}
	r, e := s.SetRefresh(ctx, v.ID, Refresh{Action: "sync", EverySeconds: 60})
	if e != nil {
		t.Fatal(e)
	}
	paused, e := s.SetRefresh(ctx, v.ID, Refresh{Action: "sync", EverySeconds: 60, Paused: true, LastSuccess: "forged", Error: "forged"})
	if e != nil || paused.LastSuccess != "" || paused.Error != "" {
		t.Fatalf("client forged execution state: %+v %v", paused, e)
	}
	if _, e = s.Invoke(ctx, v.ID, "sync", "refresh:"+r.NextAt, nil, true); !errors.Is(e, ErrConflict) {
		t.Fatalf("stale timer ran after pause: %v", e)
	}
	if runs, e := s.ActionRuns(ctx, v.ID); e != nil || len(runs) != 0 {
		t.Fatalf("%+v %v", runs, e)
	}
	if _, e = s.RunRefresh(ctx, v.ID, "explicit-while-paused"); e != nil {
		t.Fatal("explicit refresh must remain available", e)
	}
}

func TestCancelWaitsForDispatchHandoffAndStopsTheRuntime(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	s, _ := testStore(t)
	v, e := s.Create(ctx, "Trip", "chat", "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.DefineAction(ctx, v.ID, Action{Name: "sync", Title: "Sync", Prompt: "Read source"}); e != nil {
		t.Fatal(e)
	}
	j, e := s.Invoke(ctx, v.ID, "sync", "confirmed", nil, false)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Confirm(ctx, v.ID, j.ID); e != nil {
		t.Fatal(e)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	var ready, stopped atomic.Bool
	runner := &Executor{Store: s, Dispatch: func(ctx context.Context, _ ActionRun) error {
		close(entered)
		select {
		case <-release:
			ready.Store(true)
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}, Cancel: func(context.Context, ActionRun) error {
		if !ready.Load() {
			return errors.New("cancel missed runtime creation")
		}
		stopped.Store(true)
		return nil
	}}
	s.Executor = runner
	tickDone := make(chan error, 1)
	go func() { tickDone <- runner.Tick(ctx, time.Now()) }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancelDone := make(chan error, 1)
	go func() { _, e := s.CancelActionRun(ctx, v.ID, j.ID); cancelDone <- e }()
	select {
	case e := <-cancelDone:
		close(release)
		t.Fatalf("cancellation returned before dispatch established its runtime: %v", e)
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	if e = <-tickDone; e != nil {
		t.Fatal(e)
	}
	if e = <-cancelDone; e != nil {
		t.Fatal(e)
	}
	current, e := s.ActionRun(ctx, v.ID, j.ID)
	if e != nil || current.Status != "cancelled" || !stopped.Load() {
		t.Fatalf("%+v stopped=%v %v", current, stopped.Load(), e)
	}
}

func TestSpaceActionsReuseAndSerializeTheOriginatingChat(t *testing.T) {
	ctx := t.Context()
	s, _ := testStore(t)
	v, e := s.Create(ctx, "Trip", "original-chat", "")
	if e != nil {
		t.Fatal(e)
	}
	var runs []ActionRun
	for _, name := range []string{"calendar", "refresh"} {
		if _, e = s.DefineAction(ctx, v.ID, Action{Name: name, Title: name, Prompt: "Do the requested task"}); e != nil {
			t.Fatal(e)
		}
		j, e := s.Invoke(ctx, v.ID, name, name, nil, false)
		if e != nil {
			t.Fatal(e)
		}
		if j.SessionID != "original-chat" {
			t.Fatal("action created another chat", j.SessionID)
		}
		if _, e = s.Confirm(ctx, v.ID, j.ID); e != nil {
			t.Fatal(e)
		}
		runs = append(runs, j)
	}
	ready, calls := false, 0
	runner := &Executor{Store: s, Ready: func(context.Context, ActionRun) (bool, error) { return ready, nil }, Dispatch: func(ctx context.Context, j ActionRun) error {
		calls++
		return s.StageResult(ctx, j.SpaceID, j.ID, j.SessionID, json.RawMessage(`{"ok":true}`))
	}, Observe: func(context.Context, ActionRun) (bool, bool, error) { return true, true, nil }}
	if e = runner.Tick(ctx, time.Now()); e != nil || calls != 0 {
		t.Fatal("busy original chat did not wait", calls, e)
	}
	for _, j := range runs {
		current, _ := s.ActionRun(ctx, v.ID, j.ID)
		if current.Status != "queued" {
			t.Fatal(current)
		}
	}
	ready = true
	if e = runner.Tick(ctx, time.Now()); e != nil || calls != 1 {
		t.Fatal("same chat actions were not serialized", calls, e)
	}
	if e = runner.Tick(ctx, time.Now()); e != nil || calls != 2 {
		t.Fatal("second action did not continue", calls, e)
	}
}

func TestActionsStayInEachSpacesOriginatingConversation(t *testing.T) {
	s, _ := testStore(t)
	ctx := t.Context()
	for _, sid := range []string{"first-chat", "second-chat"} {
		v, err := s.Create(ctx, "Trip", sid, "travel")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.DefineAction(ctx, v.ID, Action{Name: "calendar", Title: "Calendar", Prompt: "Create the requested event", Background: true}); err != nil {
			t.Fatal(err)
		}
		j, err := s.Invoke(ctx, v.ID, "calendar", "user", nil, false)
		if err != nil || j.SessionID != sid || j.Status != "awaiting_confirmation" {
			t.Fatal(j, err)
		}
		if _, err = s.Confirm(ctx, v.ID, j.ID); err != nil {
			t.Fatal(err)
		}
		if err = s.Claim(ctx, j); err != nil {
			t.Fatal(err)
		}
		if err = s.StageResult(ctx, v.ID, j.ID, "unrelated-chat", json.RawMessage(`{"ok":true}`)); err == nil {
			t.Fatal("another chat completed the action")
		}
		if err = s.StageResult(ctx, v.ID, j.ID, sid, json.RawMessage(`{"ok":true}`)); err != nil {
			t.Fatal(err)
		}
		if err = s.EndActionRun(ctx, v.ID, j.ID, "succeeded", ""); err != nil {
			t.Fatal(err)
		}
		if _, err = s.SetRefresh(ctx, v.ID, Refresh{Action: "calendar", EverySeconds: 3600}); err != nil {
			t.Fatal(err)
		}
		refresh, err := s.RunRefresh(ctx, v.ID, "refresh")
		if err != nil || refresh.SessionID != sid || refresh.Status != "queued" {
			t.Fatal("refresh left its originating conversation", refresh, err)
		}
	}
}
