package storage_test

import (
	"gowa/internal/storage"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestConfigLoadSaveAndConcurrency(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.json")

	cfg, err := storage.LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if !cfg.GetAntiCall() {
		t.Error("expected default AntiCall=true")
	}

	info, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatalf("expected config file to be created: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Errorf("expected config file perm 0600, got %o", perm)
	}

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				if (id+j)%2 == 0 {
					cfg.SetIsPublic(true)
				} else {
					cfg.ToggleIsPublic()
				}
				_ = cfg.GetIsPublic()
				if err := cfg.Save(); err != nil {
					t.Errorf("Save failed: %v", err)
				}
			}
		}(i)
	}
	wg.Wait()

	cfg.SetIsPublic(false)
	cfg.SetAntiCall(false)
	if err := cfg.Save(); err != nil {
		t.Fatalf("final Save failed: %v", err)
	}

	reloaded, err := storage.LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if reloaded.GetIsPublic() {
		t.Error("expected reloaded IsPublic=false")
	}
	if reloaded.GetAntiCall() {
		t.Error("expected reloaded AntiCall=false")
	}
	if !reloaded.ToggleAntiCall() || !reloaded.GetAntiCall() {
		t.Error("expected ToggleAntiCall to switch back to true")
	}

	reloaded.SetPrefix("!")
	if got := reloaded.GetPrefix(); got != "!" {
		t.Errorf("GetPrefix() = %q, want !", got)
	}
	reloaded.SetPrefix("   ")
	if got := reloaded.GetPrefix(); got != "." {
		t.Errorf("empty SetPrefix fallback = %q, want .", got)
	}
}
