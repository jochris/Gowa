package command_test

import (
	"fmt"
	"gowa/internal/command"
	"sync"
	"testing"
)

func TestSentCache(t *testing.T) {
	sc := command.NewSentCache()
	defer sc.Stop()

	if sc.Has("") {
		t.Error("empty ID should not be in cache")
	}
	sc.Add("")
	if sc.Has("") {
		t.Error("empty ID should never be added")
	}

	sc.Add("MSG123")
	if !sc.Has("MSG123") {
		t.Error("expected MSG123 in cache")
	}
	if sc.Has("UNKNOWN") {
		t.Error("unexpected UNKNOWN in cache")
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				key := fmt.Sprintf("ID-%d-%d", id, j)
				sc.Add(key)
				_ = sc.Has(key)
			}
		}(i)
	}
	wg.Wait()

	sc.Stop()
	sc.Stop()
}

func TestRegistry(t *testing.T) {
	cmd := &command.Command{
		Name:  "testcmd",
		Cmd:   "TestCmd",
		Categ: "TestCat",
		Desc:  "Command untuk pengujian",
		Alias: []string{"tc", "TestAlias"},
		Execute: func(ctx *command.Context) error {
			return nil
		},
	}

	command.Register(cmd)

	for _, trigger := range []string{"testcmd", "TESTCMD", "tc", "testalias"} {
		found, ok := command.Find(trigger)
		if !ok || found == nil || found.Name != "testcmd" {
			t.Errorf("Find(%q) failed: ok=%v, found=%v", trigger, ok, found)
		}
	}

	byCat := command.GetByCategory("testcat")
	if len(byCat) == 0 {
		t.Error("expected at least 1 command in category testcat")
	}

	cats := command.GetCategories()
	foundCat := false
	for _, c := range cats {
		if c == "testcat" {
			foundCat = true
			break
		}
	}
	if !foundCat {
		t.Errorf("expected testcat in categories %v", cats)
	}
}
