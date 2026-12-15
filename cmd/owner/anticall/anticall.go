package anticall

import (
	"fmt"
	"strings"

	"gowa/internal/command"
	"gowa/internal/util"
)

func init() {
	command.Register(&command.Command{
		Name:    "anticall",
		Cmd:     "anticall",
		Categ:   "owner",
		Desc:    "Aktifkan atau matikan tolak panggilan otomatis (Khusus Owner)",
		Alias:   []string{"ac", "antitelpon"},
		Execute: handleAntiCall,
	})
}

func handleAntiCall(ctx *command.Context) error {
	if !ctx.IsOwner {
		return nil
	}

	if len(ctx.Args) > 0 {
		switch strings.ToLower(strings.TrimSpace(ctx.Args[0])) {
		case "on", "enable", "true", "1":
			ctx.Config.SetAntiCall(true)
			if err := ctx.Config.Save(); err != nil {
				util.Warn("Config", "Gagal menyimpan config anticall: %v", err)
			}
			return ctx.Reply("*Anti-Call:* `on`")

		case "off", "disable", "false", "0":
			ctx.Config.SetAntiCall(false)
			if err := ctx.Config.Save(); err != nil {
				util.Warn("Config", "Gagal menyimpan config anticall: %v", err)
			}
			return ctx.Reply("*Anti-Call:* `off`")

		case "status":
			status := "off"
			if ctx.Config.GetAntiCall() {
				status = "on"
			}
			return ctx.Reply(fmt.Sprintf("*Anti-Call:* `%s`", status))

		default:
			return ctx.Reply(fmt.Sprintf("*Usage:* `%santicall [on|off|status]`", ctx.BotPrefix))
		}
	}

	enabled := ctx.Config.ToggleAntiCall()
	if err := ctx.Config.Save(); err != nil {
		util.Warn("Config", "Gagal menyimpan config anticall: %v", err)
	}
	status := "off"
	if enabled {
		status = "on"
	}
	return ctx.Reply(fmt.Sprintf("*Anti-Call:* `%s`", status))
}
