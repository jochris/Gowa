package bot

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gowa/internal/storage"
)

func TestSubBotBlocksShellShortcut(t *testing.T) {
	trig, _, _, _, ok := parseCommandInputWithOptions("$ ls -la", ".", true, false)
	if !ok || trig != "$" {
		t.Fatalf("main bot owner should be allowed $ shortcut, got ok=%v trig=%q", ok, trig)
	}

	trig, _, _, _, ok = parseCommandInputWithOptions("$ ls -la", ".", true, true)
	if ok || trig != "" {
		t.Fatalf("sub-bot must NEVER allow $ shortcut even for sub-bot owner, got ok=%v trig=%q", ok, trig)
	}
}

func TestClientStateIsolation(t *testing.T) {
	mainState := newClientState("MAIN")
	subState := newClientState("SUB")

	mainState.isOfflineSyncing.Store(true)
	if subState.isOfflineSyncing.Load() {
		t.Fatal("subState should not share isOfflineSyncing with mainState")
	}

	cfg := &storage.Config{IgnoreOffline: true}
	past := time.Now().Add(-10 * time.Minute)
	subState.setConnectedNow()
	if !subState.isOfflineEvent(past, cfg) {
		t.Error("expected timestamp 10m ago to be treated as offline")
	}
	if subState.isOfflineEvent(time.Now(), cfg) {
		t.Error("expected current timestamp not to be treated as offline")
	}
}

func TestSubBotManagerConfigAndLimits(t *testing.T) {
	tmpDir := t.TempDir()
	mainCfg := &storage.Config{
		BotName:        "Gowa",
		Prefix:         ".",
		DBPath:         filepath.Join(tmpDir, "gowa.db"),
		LogLevel:       "INFO",
		IsPublic:       false,
		OwnerNumbers:   []string{"62895416602000"},
		IgnoreOffline:  true,
		DeleteReaction: "❌",
		LuneeAPIKey:    "secret-lunee",
		YTDLAPIKey:     "secret-ytdl",
		MaxSubBots:     2,
	}

	mgr := NewSubBotManager(mainCfg, nil, nil)
	if mgr.MaxSubBots() != 2 {
		t.Fatalf("MaxSubBots = %d, want 2", mgr.MaxSubBots())
	}

	if err := os.MkdirAll(mgr.baseDir, 0700); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}

	subCfg := mgr.buildSubConfig("6281234567890")
	wantDB := filepath.Join(mgr.baseDir, "6281234567890", "data.db")
	wantCfg := filepath.Join(mgr.baseDir, "6281234567890", "config.json")
	if subCfg.DBPath != wantDB {
		t.Errorf("subCfg.DBPath = %q, want %q", subCfg.DBPath, wantDB)
	}
	if subCfg.FilePath != wantCfg {
		t.Errorf("subCfg.FilePath = %q, want %q", subCfg.FilePath, wantCfg)
	}
	if _, err := os.Stat(wantCfg); err != nil {
		t.Errorf("expected config file at %q: %v", wantCfg, err)
	}
	if subCfg.PhoneNumber != "6281234567890" {
		t.Errorf("subCfg.PhoneNumber = %q, want 6281234567890", subCfg.PhoneNumber)
	}
	if len(subCfg.OwnerNumbers) != 1 || subCfg.OwnerNumbers[0] != "6281234567890" {
		t.Errorf("subCfg.OwnerNumbers = %v, want [6281234567890]", subCfg.OwnerNumbers)
	}
	if !subCfg.GetIsPublic() {
		t.Error("expected new sub-bot to default to IsPublic=true without affecting mainCfg")
	}
	if mainCfg.GetIsPublic() {
		t.Error("mainCfg.IsPublic must remain false")
	}

	if _, err := mgr.StartPairing(context.Background(), "123", "tester"); err == nil {
		t.Error("expected error for invalid short phone number")
	}

	mgr.mu.Lock()
	mgr.bots["6282222222222"] = &subBotInstance{phone: "6282222222222", cfg: subCfg, startedAt: time.Now()}
	mgr.bots["6281111111111"] = &subBotInstance{phone: "6281111111111", cfg: subCfg, startedAt: time.Now()}
	mgr.mu.Unlock()

	list := mgr.List()
	if len(list) != 2 || list[0].Phone != "6281111111111" || list[1].Phone != "6282222222222" {
		t.Fatalf("unexpected List(): %+v", list)
	}

	if _, err := mgr.StartPairing(context.Background(), "6283333333333", "tester"); err == nil {
		t.Error("expected capacity full error")
	}

	if err := mgr.Stop("6281111111111", true); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
	if len(mgr.List()) != 1 {
		t.Fatalf("expected 1 remaining sub-bot, got %d", len(mgr.List()))
	}

	mgr.StopAll()
	if len(mgr.List()) != 0 {
		t.Fatalf("expected 0 sub-bots after StopAll, got %d", len(mgr.List()))
	}
}
