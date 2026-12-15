package system

import (
	"gowa/internal/command"
	"gowa/internal/util"
)

func init() {
	command.Register(&command.Command{
		Name:    "os",
		Cmd:     "os",
		Categ:   "system",
		Desc:    "Menampilkan info server",
		Alias:   []string{"infoserver", "server"},
		Execute: handleOS,
	})
}

func handleOS(ctx *command.Context) error {
	return ctx.Reply(util.GetDetailedSystemReport())
}
