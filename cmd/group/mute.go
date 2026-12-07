package group

import (
	"fmt"
	"strings"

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
	acc, err := fetchGroupAccess(ctx)
	if err != nil {
		return ctx.Reply("❌ " + err.Error())
	}
	if !acc.senderIsAdmin {
		return ctx.Reply("❌ Perintah ini hanya untuk admin grup atau owner bot.")
	}

	store := storage.GetGroupStore(ctx.Config.DBPath)
	groupJID := ctx.Chat.ToNonAD().String()
	trigger := strings.ToLower(ctx.Command)

	if trigger == "unmute" || trigger == "unmutegc" {
		if _, err := store.Update(groupJID, func(s *storage.GroupSettings) {
			s.Muted = false
		}); err != nil {
			return ctx.Reply("❌ Gagal menyimpan pengaturan grup: " + err.Error())
		}
		return ctx.Reply("🔊 *Mute:* `off` (bot aktif kembali di grup ini)")
	}

	if len(ctx.Args) > 0 {
		switch strings.ToLower(strings.TrimSpace(ctx.Args[0])) {
		case "on", "enable", "true", "1":
			if _, err := store.Update(groupJID, func(s *storage.GroupSettings) {
				s.Muted = true
			}); err != nil {
				return ctx.Reply("❌ Gagal menyimpan pengaturan grup: " + err.Error())
			}
			return ctx.Reply("🔇 *Mute:* `on` (bot dibisukan di grup ini)")

		case "off", "disable", "false", "0":
			if _, err := store.Update(groupJID, func(s *storage.GroupSettings) {
				s.Muted = false
			}); err != nil {
				return ctx.Reply("❌ Gagal menyimpan pengaturan grup: " + err.Error())
			}
			return ctx.Reply("🔊 *Mute:* `off` (bot aktif kembali di grup ini)")

		case "status":
			cur := store.Get(groupJID)
			status := "off"
			if cur.Muted {
				status = "on"
			}
			return ctx.Reply(fmt.Sprintf("*Mute Grup:* `%s`", status))

		default:
			return ctx.Reply(fmt.Sprintf("*Usage:* `%smute [on|off|status]` atau `%sunmute`", ctx.BotPrefix, ctx.BotPrefix))
		}
	}

	updated, err := store.Update(groupJID, func(s *storage.GroupSettings) {
		s.Muted = !s.Muted
	})
	if err != nil {
		return ctx.Reply("❌ Gagal menyimpan pengaturan grup: " + err.Error())
	}
	if updated.Muted {
		return ctx.Reply("🔇 *Mute:* `on` (bot dibisukan di grup ini)")
	}
	return ctx.Reply("🔊 *Mute:* `off` (bot aktif kembali di grup ini)")
}
