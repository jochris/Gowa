package setprefix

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
		return ctx.Reply(fmt.Sprintf("*Prefix:* `%s`\n*Usage:* `%ssetprefix <prefix>`", ctx.Config.GetPrefix(), ctx.BotPrefix))
	}

	if strings.ContainsAny(newPrefix, " \t\n\r") {
		return ctx.Reply("*Error:* Prefix tidak boleh mengandung spasi.")
	}
	if utf8.RuneCountInString(newPrefix) > 5 {
		return ctx.Reply("*Error:* Prefix maksimal 5 karakter.")
	}

	ctx.Config.SetPrefix(newPrefix)
	if err := ctx.Config.Save(); err != nil {
		return ctx.Reply("*Error:* Prefix berubah di memori, gagal simpan config: " + err.Error())
	}

	return ctx.Reply(fmt.Sprintf("*Prefix:* `%s`", newPrefix))
}
