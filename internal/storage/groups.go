package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type GroupSettings struct {
	Welcome     bool   `json:"welcome"`
	WelcomeText string `json:"welcome_text,omitempty"`
	GoodbyeText string `json:"goodbye_text,omitempty"`
	Muted       bool   `json:"muted,omitempty"`
}

type GroupStore struct {
	mu     sync.RWMutex
	path   string
	groups map[string]GroupSettings
}

var (
	groupStoresMu sync.Mutex
	groupStores   = make(map[string]*GroupStore)
)

func GetGroupStore(dbPath string) *GroupStore {
	dir := filepath.Dir(dbPath)
	if dir == "" || dir == "." {
		dir = "data"
	}
	storePath := filepath.Join(dir, "groups.json")

	groupStoresMu.Lock()
	defer groupStoresMu.Unlock()

	if existing, ok := groupStores[storePath]; ok {
		return existing
	}

	gs := &GroupStore{
		path:   storePath,
		groups: make(map[string]GroupSettings),
	}
	gs.load()
	groupStores[storePath] = gs
	return gs
}

func (gs *GroupStore) load() {
	data, err := os.ReadFile(gs.path)
	if err != nil {
		return
	}
	var loaded map[string]GroupSettings
	if err := json.Unmarshal(data, &loaded); err == nil && loaded != nil {
		gs.groups = loaded
	}
}

func (gs *GroupStore) saveLocked() error {
	data, err := json.MarshalIndent(gs.groups, "", "  ")
	if err != nil {
		return fmt.Errorf("gagal serialisasi pengaturan grup: %w", err)
	}

	dir := filepath.Dir(gs.path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("gagal membuat direktori pengaturan grup: %w", err)
		}
	}

	tmpPath := gs.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return fmt.Errorf("gagal menulis pengaturan grup: %w", err)
	}
	if err := os.Rename(tmpPath, gs.path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("gagal menyimpan pengaturan grup: %w", err)
	}
	return nil
}

func (gs *GroupStore) Get(groupJID string) GroupSettings {
	gs.mu.RLock()
	defer gs.mu.RUnlock()
	return gs.groups[groupJID]
}

func (gs *GroupStore) Update(groupJID string, fn func(*GroupSettings)) (GroupSettings, error) {
	gs.mu.Lock()
	defer gs.mu.Unlock()

	cur := gs.groups[groupJID]
	fn(&cur)
	gs.groups[groupJID] = cur
	if err := gs.saveLocked(); err != nil {
		return cur, err
	}
	return cur, nil
}
