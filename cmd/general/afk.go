package general

import (
	"fmt"
	"strings"

	"gowa/internal/command"
	"gowa/internal/storage"
)

func init() {
	command.Register(&command.Command{
		Name:    "afk",
		Cmd:     "afk",
		Categ:   "general",
		Desc:    "Tandai status AFK dengan alasan opsional",
		Alias:   nil,
		Execute: handleAFK,
	})
}

func handleAFK(ctx *command.Context) error {
	reason := strings.TrimSpace(ctx.RawArgs)
	if reason == "" {
		reason = "Tanpa alasan"
	}

	primaryUser := ctx.Sender.ToNonAD().User
	altUser := ""
	if !ctx.SenderPN.IsEmpty() && ctx.SenderPN.User != primaryUser {
		altUser = ctx.SenderPN.ToNonAD().User
	}

	name := ""
	if ctx.Event != nil && ctx.Event.Info.PushName != "" {
		name = ctx.Event.Info.PushName
	}
	if name == "" {
		name = primaryUser
	}

	store := storage.GetAFKStore(ctx.Config.DBPath)
	entry, err := store.Set(primaryUser, altUser, name, reason)
	if err != nil {
		return ctx.Reply("❌ Gagal menyimpan status AFK: " + err.Error())
	}

	mentionJID := ctx.Sender.ToNonAD()
	text := fmt.Sprintf("💤 @%s sekarang sedang *AFK*\n• *Alasan:* %s", mentionJID.User, entry.Reason)
	return ctx.ReplyWithMentions(text, mentionJID.String())
}
