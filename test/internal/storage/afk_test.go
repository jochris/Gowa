package storage_test

import (
	"gowa/internal/storage"
	"path/filepath"
	"testing"
	"time"
)

func TestAFKStoreLifecycle(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "gowa.db")
	store := storage.GetAFKStore(dbPath)

	entry, err := store.Set("123456789", "628123456789", "Tester", "tidur")
	if err != nil {
		t.Fatalf("Set AFK failed: %v", err)
	}
	if entry.Reason != "tidur" {
		t.Errorf("Reason = %q, want tidur", entry.Reason)
	}

	got, ok := store.Lookup("628123456789")
	if !ok || got.Reason != "tidur" {
		t.Fatalf("Lookup by AltUser failed: ok=%v got=%+v", ok, got)
	}

	cleared, ok := store.Clear("628123456789")
	if !ok || cleared.User != "123456789" {
		t.Fatalf("Clear by AltUser failed: ok=%v cleared=%+v", ok, cleared)
	}

	if _, still := store.Lookup("123456789"); still {
		t.Error("expected user to be cleared from AFK store")
	}
}

func TestFormatAFKDuration(t *testing.T) {
	if got := storage.FormatAFKDuration(42 * time.Second); got != "42 detik" {
		t.Errorf("got %q, want 42 detik", got)
	}
	if got := storage.FormatAFKDuration(2*time.Hour + 5*time.Minute + 3*time.Second); got != "2 jam 5 menit 3 detik" {
		t.Errorf("got %q, want 2 jam 5 menit 3 detik", got)
	}
}
