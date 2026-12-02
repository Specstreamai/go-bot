package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Remote is the Host's in-memory release directory. Only Run/Refresh fetch
// upstream; reads, installation and client refreshes use the current snapshot.
type Remote struct {
	URL       string
	Client    *http.Client
	Interval  time.Duration
	refreshMu sync.Mutex
	mu        sync.RWMutex
	entries   []Entry
	etag      string
	ready     chan struct{}
	once      sync.Once
}

func NewRemote(url string) *Remote {
	return &Remote{URL: url, Interval: 5 * time.Minute, Client: &http.Client{Timeout: 10 * time.Second}, ready: make(chan struct{})}
}
func cloneEntries(entries []Entry) []Entry {
	if entries == nil {
		return nil
	}
	raw, _ := json.Marshal(entries)
	var copy []Entry
	_ = json.Unmarshal(raw, &copy)
	return copy
}

// Entries is a detached read of the current snapshot, without upstream I/O.
func (s *Remote) Entries(ctx context.Context) ([]Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.entries == nil {
		return nil, errors.New("plugin_catalog_unavailable")
	}
	return cloneEntries(s.entries), nil
}
func (s *Remote) Wait(ctx context.Context) error {
	select {
	case <-s.ready:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Refresh replaces only a validated directory. Slow/failed upstream requests
// never block readers or discard the last known-good snapshot.
func (s *Remote) Refresh(ctx context.Context) error {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Cache-Control", "no-cache")
	s.mu.RLock()
	etag, present := s.etag, s.entries != nil
	s.mu.RUnlock()
	if etag != "" {
		request.Header.Set("If-None-Match", etag)
	}
	response, err := s.Client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotModified && present {
		return nil
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("plugin catalog returned HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (4<<20)+1))
	if err != nil {
		return err
	}
	if len(data) > 4<<20 {
		return errors.New("plugin catalog exceeds 4 MiB")
	}
	entries, err := Parse(data)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.entries, s.etag = entries, response.Header.Get("ETag")
	s.mu.Unlock()
	s.once.Do(func() { close(s.ready) })
	return nil
}

// Run fetches immediately and periodically, independently of client traffic.
// The callback receives failures for logging, including the first failed fetch.
func (s *Remote) Run(ctx context.Context, onError func(error)) {
	refresh := func() {
		if err := s.Refresh(ctx); err != nil && ctx.Err() == nil && onError != nil {
			onError(err)
		}
	}
	refresh()
	interval := s.Interval
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			refresh()
		}
	}
}
