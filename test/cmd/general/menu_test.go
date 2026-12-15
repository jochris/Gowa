package general_test

import (
	"strings"
	"testing"

	"gowa/cmd/general"
	"gowa/internal/command"
)

func TestBuildMenuTextHidesOwnerCategoryFromNonOwner(t *testing.T) {
	command.Register(&command.Command{
		Name:  "owneronlytest",
		Cmd:   "owneronlytest",
		Categ: "owner",
		Desc:  "test",
	})

	ownerMenu := general.BuildMenuText("GOWA", ".", true)
	if !strings.Contains(ownerMenu, "*Owner*") {
		t.Error("owner menu should contain the Owner category")
	}
	if !strings.Contains(ownerMenu, ".owneronlytest") {
		t.Error("owner menu should contain owner commands")
	}

	publicMenu := general.BuildMenuText("GOWA", ".", false)
	if strings.Contains(publicMenu, "*Owner*") {
		t.Error("non-owner menu must not contain the Owner category")
	}
	if strings.Contains(publicMenu, "owneronlytest") {
		t.Error("non-owner menu must not contain owner commands")
	}
	if !strings.Contains(publicMenu, ".menu") {
		t.Error("non-owner menu should still contain public commands")
	}
}
