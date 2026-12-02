package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestRemoteReadsNeverFetchAndFailedRefreshRetainsHistory(t *testing.T) {
	var version, calls atomic.Int32
	version.Store(1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		v := version.Load()
		if v == 0 {
			http.Error(w, "offline", 503)
			return
		}
		if v == 3 {
			_, _ = w.Write([]byte(`invalid`))
			return
		}
		etag := `"one"`
		entries := []Entry{reviewed()}
		if v == 2 {
			next := reviewed()
			next.Version = "2.0.0"
			next.Source.Spec = "@fixture/mail@2.0.0"
			entries = append(entries, next)
			etag = `"two"`
		}
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(304)
			return
		}
		w.Header().Set("ETag", etag)
		_ = json.NewEncoder(w).Encode(entries)
	}))
	defer upstream.Close()
	remote := NewRemote(upstream.URL)
	if _, err := remote.Entries(t.Context()); err == nil || calls.Load() != 0 {
		t.Fatal("read fetched or invented a directory")
	}
	if err := remote.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	first, _ := remote.Entries(t.Context())
	first[0].Name = "mutated"
	version.Store(2)
	for range 10 {
		current, err := remote.Entries(t.Context())
		if err != nil || len(current) != 1 || current[0].Name == "mutated" {
			t.Fatal(current, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("reads fetched", calls.Load())
	}
	if err := remote.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := remote.Refresh(t.Context()); err != nil {
		t.Fatal("304", err)
	}
	for _, v := range []int32{0, 3} {
		version.Store(v)
		if remote.Refresh(t.Context()) == nil {
			t.Fatal("failure ignored")
		}
		current, err := remote.Entries(t.Context())
		if err != nil || len(current) != 2 || Latest(current)[0].Version != "2.0.0" {
			t.Fatal(current, err)
		}
	}
	version.Store(2)
	if remote.Refresh(t.Context()) != nil {
		t.Fatal("304 did not recover")
	}
	other := NewRemote(upstream.URL)
	if _, err := other.Entries(t.Context()); err == nil {
		t.Fatal("different Hosts shared their cache")
	}
}
func TestHostTimerRefreshesWithoutClientsAndRecoversFirstFailure(t *testing.T) {
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := calls.Add(1)
		if count == 1 {
			http.Error(w, "temporarily offline", 503)
			return
		}
		entries := []Entry{reviewed()}
		if count > 2 {
			next := reviewed()
			next.Version = "2.0.0"
			next.Source.Spec = "@fixture/mail@2.0.0"
			entries = append(entries, next)
		}
		_ = json.NewEncoder(w).Encode(entries)
	}))
	defer upstream.Close()
	remote := NewRemote(upstream.URL)
	remote.Interval = 15 * time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	var failures atomic.Int32
	go func() { defer close(done); remote.Run(ctx, func(error) { failures.Add(1) }) }()
	wait, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	if err := remote.Wait(wait); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(time.Second)
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		entries, _ := remote.Entries(t.Context())
		if len(entries) == 2 {
			break
		}
		select {
		case <-deadline:
			t.Fatal("timer did not discover new version")
		case <-ticker.C:
		}
	}
	if failures.Load() != 1 || calls.Load() < 3 {
		t.Fatal(failures.Load(), calls.Load())
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("refresh worker ignored shutdown")
	}
	cancelled, stopWait := context.WithCancel(t.Context())
	stopWait()
	if err := NewRemote(upstream.URL).Wait(cancelled); err == nil {
		t.Fatal("waiting ignored shutdown")
	}
}
func TestSlowRefreshDoesNotBlockReadersOrShutdown(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) > 1 {
			close(started)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		_ = json.NewEncoder(w).Encode([]Entry{reviewed()})
	}))
	defer upstream.Close()
	remote := NewRemote(upstream.URL)
	if err := remote.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- remote.Refresh(ctx) }()
	<-started
	read := make(chan error, 1)
	go func() { _, err := remote.Entries(t.Context()); read <- err }()
	select {
	case err := <-read:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		close(release)
		t.Fatal("read blocked behind network I/O")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancel ignored")
		}
	case <-time.After(time.Second):
		close(release)
		t.Fatal("shutdown blocked")
	}
}
