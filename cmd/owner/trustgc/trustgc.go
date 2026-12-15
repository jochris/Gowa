package trustgc

import (
	"fmt"
	"strings"

	"gowa/internal/command"
	"gowa/internal/util"
)

func init() {
	command.Register(&command.Command{
		Name:    "trustgc",
		Cmd:     "trustgc",
		Categ:   "owner",
		Desc:    "Trust grup ini agar tetap direspon walau mode self (Khusus Owner)",
		Alias:   []string{"trustgroup"},
		Execute: handleTrustGC,
	})
	command.Register(&command.Command{
		Name:    "untrustgc",
		Cmd:     "untrustgc",
		Categ:   "owner",
		Desc:    "Cabut trust grup ini (Khusus Owner)",
		Alias:   []string{"untrustgroup"},
		Execute: handleUntrustGC,
	})
	command.Register(&command.Command{
		Name:    "listtrustgc",
		Cmd:     "listtrustgc",
		Categ:   "owner",
		Desc:    "Lihat daftar grup terpercaya (Khusus Owner)",
		Alias:   []string{"trustgclist"},
		Execute: handleListTrustGC,
	})
}

func saveTrustConfig(ctx *command.Context) {
	if err := ctx.Config.Save(); err != nil {
		util.Warn("Config", "Gagal menyimpan config trustgc: %v", err)
	}
}

func handleTrustGC(ctx *command.Context) error {
	if !ctx.IsOwner || ctx.IsSubBot {
		return nil
	}
	if !ctx.IsGroup {
		return ctx.Reply("❌ Perintah ini hanya bisa di grup.")
	}
	jid := ctx.Chat.ToNonAD().String()
	if ctx.Config.AddTrustedGroup(jid) {
		saveTrustConfig(ctx)
		return ctx.Reply("✅ Grup ini sekarang *trusted*. Walau mode bot `self`, perintah di grup ini tetap direspon.")
	}
	return ctx.Reply("ℹ️ Grup ini sudah trusted.")
}

func handleUntrustGC(ctx *command.Context) error {
	if !ctx.IsOwner || ctx.IsSubBot {
		return nil
	}
	if !ctx.IsGroup {
		return ctx.Reply("❌ Perintah ini hanya bisa di grup.")
	}
	jid := ctx.Chat.ToNonAD().String()
	if ctx.Config.RemoveTrustedGroup(jid) {
		saveTrustConfig(ctx)
		return ctx.Reply("✅ Trust grup ini dicabut. Di mode `self`, grup ini kembali hanya owner yang direspon.")
	}
	return ctx.Reply("ℹ️ Grup ini memang tidak trusted.")
}

func handleListTrustGC(ctx *command.Context) error {
	if !ctx.IsOwner || ctx.IsSubBot {
		return nil
	}
	groups := ctx.Config.ListTrustedGroups()
	if len(groups) == 0 {
		return ctx.Reply("Belum ada grup trusted. Pakai `.trustgc` di grup yang mau di-trust.")
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("*Grup Trusted (%d):*\n", len(groups)))
	for i, g := range groups {
		sb.WriteString(fmt.Sprintf("%d. `%s`\n", i+1, g))
	}
	return ctx.Reply(strings.TrimSpace(sb.String()))
}
