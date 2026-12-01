package catalog

import (
	"context"
	"errors"
	"sync"
)

// HostPath is available only on the authenticated Host control API. The
// Controller supplies the reviewed catalog; a Host never fetches this index.
const HostPath = "/internal/host/plugins/catalog"

// Snapshot is a Controller-provided catalog, without an upstream URL or TTL.
// It is transient metadata, not account settings or an installation record.
type Snapshot struct {
	mu      sync.RWMutex
	entries []Entry
	ready   chan struct{}
	once    sync.Once
}

func NewSnapshot() *Snapshot { return &Snapshot{ready: make(chan struct{})} }

func (s *Snapshot) Replace(data []byte) error {
	entries, err := Parse(data)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.entries = entries
	s.mu.Unlock()
	s.once.Do(func() { close(s.ready) })
	return nil
}

func (s *Snapshot) Wait(ctx context.Context) error {
	select {
	case <-s.ready:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Snapshot) Entries(ctx context.Context, _ bool) ([]Entry, error) {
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

// Freshness is decided by Controller before it forwards an install or refresh.
func (s *Snapshot) FreshEntries(ctx context.Context) ([]Entry, error) {
	return s.Entries(ctx, false)
}
