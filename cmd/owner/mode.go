package owner

import (
	"fmt"
	"strings"

	"gowa/internal/command"
	"gowa/internal/util"
)

func init() {
	command.Register(&command.Command{
		Name:    "self/public",
		Cmd:     "self/public",
		Categ:   "owner",
		Desc:    "Ubah mode bot: Self atau Public",
		Alias:   []string{"self", "public", "mode"},
		Execute: handleMode,
	})
}

func handleMode(ctx *command.Context) error {
	if !ctx.IsOwner {
		return nil
	}

	trigger := strings.ToLower(ctx.Command)

	if trigger == "self" || (len(ctx.Args) > 0 && strings.EqualFold(ctx.Args[0], "self")) {
		ctx.Config.SetIsPublic(false)
		if err := ctx.Config.Save(); err != nil {
			util.Warn("Config", "Gagal menyimpan config mode: %v", err)
		}
		return ctx.Reply("*Mode:* `self`")
	}

	if trigger == "public" || (len(ctx.Args) > 0 && strings.EqualFold(ctx.Args[0], "public")) {
		ctx.Config.SetIsPublic(true)
		if err := ctx.Config.Save(); err != nil {
			util.Warn("Config", "Gagal menyimpan config mode: %v", err)
		}
		return ctx.Reply("*Mode:* `public`")
	}

	isPublic := ctx.Config.ToggleIsPublic()
	if err := ctx.Config.Save(); err != nil {
		util.Warn("Config", "Gagal menyimpan config mode: %v", err)
	}
	status := "self"
	if isPublic {
		status = "public"
	}
	return ctx.Reply(fmt.Sprintf("*Mode:* `%s`", status))
}
