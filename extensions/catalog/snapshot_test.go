package catalog

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
)

func TestControllerSnapshotRetainsHistoryAndDoesNotRefreshItself(t *testing.T) {
	s := NewSnapshot()
	if _, err := s.Entries(t.Context(), false); err == nil {
		t.Fatal("an uninitialized Host snapshot became an empty market")
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.Wait(cancelled); err == nil {
		t.Fatal("waiting for Controller did not respect shutdown")
	}
	first := reviewed()
	next := first
	next.Version = "2.0.0"
	next.Source.Spec = "@fixture/mail@2.0.0"
	data, _ := json.Marshal([]Entry{first, next})
	if err := s.Replace(data); err != nil {
		t.Fatal(err)
	}
	if err := s.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
	entries, err := s.FreshEntries(t.Context())
	if err != nil || len(entries) != 2 || len(Latest(entries)) != 1 || Latest(entries)[0].Version != "2.0.0" {
		t.Fatal(entries, err)
	}
	entries[0].Name = "mutated by caller"
	if err := s.Replace([]byte(`invalid`)); err == nil {
		t.Fatal("invalid metadata replaced a valid Controller snapshot")
	}
	entries, _ = s.Entries(t.Context(), true)
	if len(entries) != 2 || entries[0].Name != first.Name {
		t.Fatal("Host lost or shared the Controller snapshot", entries)
	}
	if err := s.Replace([]byte(`[]`)); err != nil {
		t.Fatal(err)
	}
	entries, err = s.Entries(t.Context(), false)
	if err != nil || entries == nil || len(entries) != 0 {
		t.Fatal("an intentionally empty catalog must remain a valid array", entries, err)
	}
}

func TestControllerSnapshotConcurrentDeliveryAndReads(t *testing.T) {
	s := NewSnapshot()
	data, _ := json.Marshal([]Entry{reviewed()})
	if err := s.Replace(data); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			for range 20 {
				if err := s.Replace(data); err != nil {
					t.Error(err)
				}
				entries, err := s.Entries(t.Context(), false)
				if err != nil || len(entries) != 1 {
					t.Error(entries, err)
				}
			}
		})
	}
	group.Wait()
}
