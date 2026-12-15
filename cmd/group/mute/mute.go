package mute

import (
	"fmt"
	"strings"

	"gowa/cmd/group/shared"
	"gowa/internal/command"
	"gowa/internal/storage"
)

func init() {
	command.Register(&command.Command{
		Name:    "mute",
		Cmd:     "mute",
		Categ:   "group",
		Desc:    "Bisukan atau aktifkan kembali bot di grup ini (Admin / Owner)",
		Alias:   []string{"unmute", "mutegc", "unmutegc"},
		Execute: handleMute,
	})
}

func handleMute(ctx *command.Context) error {
	acc, err := shared.FetchGroupAccess(ctx)
	if err != nil {
		return ctx.Reply("*Error:* " + err.Error())
	}
	if !acc.SenderIsAdmin {
		return ctx.Reply("*Error:* Perintah ini hanya untuk admin grup atau owner bot.")
	}

	store := storage.GetGroupStore(ctx.Config.DBPath)
	groupJID := ctx.Chat.ToNonAD().String()
	trigger := strings.ToLower(ctx.Command)

	if trigger == "unmute" || trigger == "unmutegc" {
		if _, err := store.Update(groupJID, func(s *storage.GroupSettings) {
			s.Muted = false
		}); err != nil {
			return ctx.Reply("*Error:* Gagal menyimpan pengaturan grup: " + err.Error())
		}
		return ctx.Reply("*Mute:* `off`")
	}

	if len(ctx.Args) > 0 {
		switch strings.ToLower(strings.TrimSpace(ctx.Args[0])) {
		case "on", "enable", "true", "1":
			if _, err := store.Update(groupJID, func(s *storage.GroupSettings) {
				s.Muted = true
			}); err != nil {
				return ctx.Reply("*Error:* Gagal menyimpan pengaturan grup: " + err.Error())
			}
			return ctx.Reply("*Mute:* `on`")

		case "off", "disable", "false", "0":
			if _, err := store.Update(groupJID, func(s *storage.GroupSettings) {
				s.Muted = false
			}); err != nil {
				return ctx.Reply("*Error:* Gagal menyimpan pengaturan grup: " + err.Error())
			}
			return ctx.Reply("*Mute:* `off`")

		case "status":
			cur := store.Get(groupJID)
			status := "off"
			if cur.Muted {
				status = "on"
			}
			return ctx.Reply(fmt.Sprintf("*Mute:* `%s`", status))

		default:
			return ctx.Reply(fmt.Sprintf("*Usage:* `%smute [on|off|status]`", ctx.BotPrefix))
		}
	}

	updated, err := store.Update(groupJID, func(s *storage.GroupSettings) {
		s.Muted = !s.Muted
	})
	if err != nil {
		return ctx.Reply("*Error:* Gagal menyimpan pengaturan grup: " + err.Error())
	}
	status := "off"
	if updated.Muted {
		status = "on"
	}
	return ctx.Reply(fmt.Sprintf("*Mute:* `%s`", status))
}
