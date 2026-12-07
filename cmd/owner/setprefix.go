package owner

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"gowa/internal/command"
)

func init() {
	command.Register(&command.Command{
		Name:    "setprefix",
		Cmd:     "setprefix",
		Categ:   "owner",
		Desc:    "Mengubah prefix perintah bot secara langsung (Khusus Owner)",
		Alias:   []string{"setpref", "prefix"},
		Execute: handleSetPrefix,
	})
}

func handleSetPrefix(ctx *command.Context) error {
	if !ctx.IsOwner {
		return nil
	}

	newPrefix := strings.TrimSpace(ctx.RawArgs)
	if newPrefix == "" {
		return ctx.Reply(fmt.Sprintf("*Prefix saat ini:* `%s`\n*Usage:* `%ssetprefix <prefix_baru>`", ctx.Config.GetPrefix(), ctx.BotPrefix))
	}

	if strings.ContainsAny(newPrefix, " \t\n\r") {
		return ctx.Reply("❌ Prefix tidak boleh mengandung spasi.")
	}
	if utf8.RuneCountInString(newPrefix) > 5 {
		return ctx.Reply("❌ Prefix maksimal 5 karakter.")
	}

	ctx.Config.SetPrefix(newPrefix)
	if err := ctx.Config.Save(); err != nil {
		return ctx.Reply("❌ Prefix berubah di memori, namun gagal disimpan ke config: " + err.Error())
	}

	return ctx.Reply(fmt.Sprintf("✅ *Prefix diubah menjadi:* `%s`", newPrefix))
}
