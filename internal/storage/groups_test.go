package storage

import (
	"path/filepath"
	"testing"
)

func TestGroupStorePersistence(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "gowa.db")
	gs := GetGroupStore(dbPath)

	gid := "120363000000000@g.us"
	if gs.Get(gid).Welcome {
		t.Fatal("expected welcome to be false by default")
	}

	updated, err := gs.Update(gid, func(s *GroupSettings) {
		s.Welcome = true
		s.WelcomeText = "Halo {user} di {group}!"
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if !updated.Welcome || updated.WelcomeText != "Halo {user} di {group}!" {
		t.Fatalf("unexpected updated settings: %+v", updated)
	}

	reloaded := &GroupStore{
		path:   gs.path,
		groups: make(map[string]GroupSettings),
	}
	reloaded.load()
	got := reloaded.Get(gid)
	if !got.Welcome || got.WelcomeText != "Halo {user} di {group}!" {
		t.Fatalf("reloaded settings mismatch: %+v", got)
	}
}
