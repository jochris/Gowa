package storage

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestConfigLoadSaveAndConcurrency(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.json")

	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg.GetLuneeAPIKey() != "" {
		t.Errorf("expected empty default LuneeAPIKey, got %q", cfg.GetLuneeAPIKey())
	}
	if cfg.GetYTDLAPIKey() != "" {
		t.Errorf("expected empty default YTDLAPIKey, got %q", cfg.GetYTDLAPIKey())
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
	if err := cfg.Save(); err != nil {
		t.Fatalf("final Save failed: %v", err)
	}

	reloaded, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if reloaded.GetIsPublic() {
		t.Error("expected reloaded IsPublic=false")
	}
}

func TestConfigEnvFallback(t *testing.T) {
	t.Setenv("LUNEE_API_KEY", "test_lunee_key")
	t.Setenv("YTDL_API_KEY", "test_ytdl_key")

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if got := cfg.GetLuneeAPIKey(); got != "test_lunee_key" {
		t.Errorf("GetLuneeAPIKey() = %q, want test_lunee_key", got)
	}
	if got := cfg.GetYTDLAPIKey(); got != "test_ytdl_key" {
		t.Errorf("GetYTDLAPIKey() = %q, want test_ytdl_key", got)
	}
}

func TestConfigParentInheritance(t *testing.T) {
	parent := &Config{
		LuneeAPIKey: "parent_lunee",
		YTDLAPIKey:  "parent_ytdl",
	}

	child := &Config{
		Parent: parent,
	}

	if got := child.GetLuneeAPIKey(); got != "parent_lunee" {
		t.Errorf("child GetLuneeAPIKey() = %q, want parent_lunee", got)
	}
	if got := child.GetYTDLAPIKey(); got != "parent_ytdl" {
		t.Errorf("child GetYTDLAPIKey() = %q, want parent_ytdl", got)
	}

	child.LuneeAPIKey = "child_lunee"
	if got := child.GetLuneeAPIKey(); got != "child_lunee" {
		t.Errorf("child with own key = %q, want child_lunee", got)
	}
}
