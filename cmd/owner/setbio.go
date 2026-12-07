package owner

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gowa/internal/command"

	"go.mau.fi/whatsmeow/types"
)

func init() {
	command.Register(&command.Command{
		Name:    "setbio",
		Cmd:     "setbio",
		Categ:   "owner",
		Desc:    "Mengubah bio / info profil WhatsApp bot (Khusus Owner)",
		Alias:   []string{"setabout", "bio"},
		Execute: handleSetBio,
	})
}

func handleSetBio(ctx *command.Context) error {
	if !ctx.IsOwner {
		return nil
	}

	bio := strings.TrimSpace(ctx.RawArgs)
	if bio == "" {
		return ctx.Reply(fmt.Sprintf("*Usage:* `%ssetbio <teks bio baru>`", ctx.BotPrefix))
	}
	if utf8.RuneCountInString(bio) > 139 {
		return ctx.Reply("❌ Bio WhatsApp maksimal 139 karakter.")
	}

	ctx.Typing()

	baseCtx := ctx.Ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(baseCtx, 15*time.Second)
	defer cancel()

	if err := ctx.Client.SetStatusMessage(reqCtx, types.SetStatusInput{Text: &bio}); err != nil {
		return ctx.Reply("❌ Gagal mengubah bio bot: " + err.Error())
	}

	return ctx.Reply(fmt.Sprintf("✅ *Bio bot berhasil diperbarui:*\n%s", bio))
}
