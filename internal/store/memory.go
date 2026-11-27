package store

import (
	"context"
	"sort"
	"strings"
	"sync"

	"multi-site-manager/internal/model"
)

// MemoryStore is an in-memory implementation of SiteStore for local testing and unit tests.
type MemoryStore struct {
	mu       sync.RWMutex
	sites    map[string]model.Site
	commands map[string][]model.CommandRecord
}

// NewMemoryStore initializes an empty thread-safe in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		sites:    make(map[string]model.Site),
		commands: make(map[string][]model.CommandRecord),
	}
}

func (m *MemoryStore) CreateSite(_ context.Context, site *model.Site) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.sites[site.ID]; exists {
		return ErrConflict
	}
	for _, existing := range m.sites {
		if strings.EqualFold(existing.Domain, site.Domain) {
			return ErrConflict
		}
	}

	m.sites[site.ID] = cloneSite(*site)
	return nil
}

func (m *MemoryStore) GetSite(_ context.Context, id string) (*model.Site, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	site, ok := m.sites[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := cloneSite(site)
	return &cp, nil
}

func (m *MemoryStore) GetSiteByAPIKey(_ context.Context, apiKey string) (*model.Site, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, site := range m.sites {
		if site.APIKey == apiKey {
			cp := cloneSite(site)
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (m *MemoryStore) ListSites(_ context.Context) ([]model.Site, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]model.Site, 0, len(m.sites))
	for _, site := range m.sites {
		out = append(out, cloneSite(site))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (m *MemoryStore) UpdateSite(_ context.Context, id string, mutate func(*model.Site) error) (*model.Site, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	site, ok := m.sites[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := cloneSite(site)
	if err := mutate(&cp); err != nil {
		return nil, err
	}
	for otherID, other := range m.sites {
		if otherID != id && strings.EqualFold(other.Domain, cp.Domain) {
			return nil, ErrConflict
		}
	}
	m.sites[id] = cloneSite(cp)
	return &cp, nil
}

func (m *MemoryStore) DeleteSite(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.sites[id]; !ok {
		return ErrNotFound
	}
	delete(m.sites, id)
	delete(m.commands, id)
	return nil
}

func (m *MemoryStore) RecordCommand(_ context.Context, cmd *model.CommandRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.sites[cmd.SiteID]; !ok {
		return ErrNotFound
	}
	m.commands[cmd.SiteID] = append([]model.CommandRecord{*cmd}, m.commands[cmd.SiteID]...)
	return nil
}

func (m *MemoryStore) ListCommands(_ context.Context, siteID string, limit int) ([]model.CommandRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if _, ok := m.sites[siteID]; !ok {
		return nil, ErrNotFound
	}
	list := m.commands[siteID]
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	out := make([]model.CommandRecord, len(list))
	copy(out, list)
	return out, nil
}

func (m *MemoryStore) Close() error {
	return nil
}

func cloneSite(s model.Site) model.Site {
	if s.Settings != nil {
		settings := make(map[string]any, len(s.Settings))
		for k, v := range s.Settings {
			settings[k] = v
		}
		s.Settings = settings
	}
	if s.Tags != nil {
		tags := make([]string, len(s.Tags))
		copy(tags, s.Tags)
		s.Tags = tags
	}
	if s.Metadata != nil {
		meta := make(map[string]string, len(s.Metadata))
		for k, v := range s.Metadata {
			meta[k] = v
		}
		s.Metadata = meta
	}
	if s.LastSeenAt != nil {
		t := *s.LastSeenAt
		s.LastSeenAt = &t
	}
	return s
}
