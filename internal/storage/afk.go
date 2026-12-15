package storage

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type AFKEntry struct {
	User    string    `json:"user"`
	AltUser string    `json:"alt_user,omitempty"`
	Name    string    `json:"name,omitempty"`
	Reason  string    `json:"reason"`
	Since   time.Time `json:"since"`
}

type AFKStore struct {
	mu      sync.RWMutex
	path    string
	entries map[string]AFKEntry
}

var (
	afkStoresMu sync.Mutex
	afkStores   = make(map[string]*AFKStore)
)

func GetAFKStore(dbPath string) *AFKStore {
	dir := filepath.Dir(dbPath)
	if dir == "" || dir == "." {
		dir = "data"
	}
	storePath := filepath.Join(dir, "afk.json")

	afkStoresMu.Lock()
	defer afkStoresMu.Unlock()

	if existing, ok := afkStores[storePath]; ok {
		return existing
	}

	s := &AFKStore{
		path:    storePath,
		entries: make(map[string]AFKEntry),
	}
	s.load()
	afkStores[storePath] = s
	return s
}

func (s *AFKStore) load() {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var loaded map[string]AFKEntry
	if err := json.Unmarshal(data, &loaded); err == nil && loaded != nil {
		s.entries = loaded
	}
}

func (s *AFKStore) saveLocked() error {
	data, err := json.MarshalIndent(s.entries, "", "  ")
	if err != nil {
		return fmt.Errorf("gagal serialisasi data AFK: %w", err)
	}

	dir := filepath.Dir(s.path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("gagal membuat direktori data AFK: %w", err)
		}
	}

	tmpPath := s.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return fmt.Errorf("gagal menulis data AFK: %w", err)
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		if rmErr := os.Remove(tmpPath); rmErr != nil {
			log.Printf("afk: gagal menghapus file sementara %s: %v", tmpPath, rmErr)
		}
		return fmt.Errorf("gagal menyimpan data AFK: %w", err)
	}
	return nil
}

func normalizeAFKKey(u string) string {
	return strings.TrimSpace(u)
}

func (s *AFKStore) Set(primaryUser, altUser, name, reason string) (AFKEntry, error) {
	primaryUser = normalizeAFKKey(primaryUser)
	altUser = normalizeAFKKey(altUser)
	if primaryUser == "" {
		primaryUser = altUser
		altUser = ""
	}
	if primaryUser == "" {
		return AFKEntry{}, fmt.Errorf("user AFK kosong")
	}

	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "Tanpa alasan"
	}

	entry := AFKEntry{
		User:    primaryUser,
		AltUser: altUser,
		Name:    strings.TrimSpace(name),
		Reason:  reason,
		Since:   time.Now(),
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.deleteMatchingLocked(primaryUser, altUser)
	s.entries[primaryUser] = entry
	if err := s.saveLocked(); err != nil {
		return entry, err
	}
	return entry, nil
}

func (s *AFKStore) Lookup(users ...string) (AFKEntry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, raw := range users {
		u := normalizeAFKKey(raw)
		if u == "" {
			continue
		}
		if entry, ok := s.entries[u]; ok {
			return entry, true
		}
	}

	for _, entry := range s.entries {
		for _, raw := range users {
			u := normalizeAFKKey(raw)
			if u == "" {
				continue
			}
			if entry.User == u || (entry.AltUser != "" && entry.AltUser == u) {
				return entry, true
			}
		}
	}

	return AFKEntry{}, false
}

func (s *AFKStore) Clear(users ...string) (AFKEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.deleteMatchingLocked(users...)
	if !ok {
		return AFKEntry{}, false
	}
	if err := s.saveLocked(); err != nil {
		log.Printf("afk: gagal menyimpan data AFK: %v", err)
	}
	return entry, true
}

func (s *AFKStore) deleteMatchingLocked(users ...string) (AFKEntry, bool) {
	for _, raw := range users {
		u := normalizeAFKKey(raw)
		if u == "" {
			continue
		}
		if entry, ok := s.entries[u]; ok {
			delete(s.entries, u)
			return entry, true
		}
	}

	for k, entry := range s.entries {
		for _, raw := range users {
			u := normalizeAFKKey(raw)
			if u == "" {
				continue
			}
			if entry.User == u || (entry.AltUser != "" && entry.AltUser == u) {
				delete(s.entries, k)
				return entry, true
			}
		}
	}

	return AFKEntry{}, false
}

func FormatAFKDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	totalSec := int64(d.Seconds())
	if totalSec < 60 {
		return fmt.Sprintf("%d detik", totalSec)
	}
	days := totalSec / 86400
	hours := (totalSec % 86400) / 3600
	mins := (totalSec % 3600) / 60
	secs := totalSec % 60

	var parts []string
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%d hari", days))
	}
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%d jam", hours))
	}
	if mins > 0 {
		parts = append(parts, fmt.Sprintf("%d menit", mins))
	}
	if secs > 0 && days == 0 {
		parts = append(parts, fmt.Sprintf("%d detik", secs))
	}
	return strings.Join(parts, " ")
}
