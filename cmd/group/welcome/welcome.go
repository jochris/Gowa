package welcome

import (
	"fmt"
	"strings"

	"gowa/cmd/group/shared"
	"gowa/internal/command"
	"gowa/internal/storage"
)

func init() {
	command.Register(&command.Command{
		Name:    "welcome",
		Cmd:     "welcome",
		Categ:   "group",
		Desc:    "Aktifkan/atur pesan sambutan anggota masuk & keluar grup (Admin / Owner)",
		Alias:   []string{"setwelcome", "goodbye"},
		Execute: handleWelcome,
	})
}

func handleWelcome(ctx *command.Context) error {
	acc, err := shared.FetchGroupAccess(ctx)
	if err != nil {
		return ctx.Reply("❌ " + err.Error())
	}
	if !acc.SenderIsAdmin {
		return ctx.Reply("❌ Perintah ini hanya untuk admin grup atau owner bot.")
	}
	if ctx.Config == nil {
		return ctx.Reply("❌ Konfigurasi tidak tersedia.")
	}

	store := storage.GetGroupStore(ctx.Config.DBPath)
	groupKey := ctx.Chat.ToNonAD().String()

	if len(ctx.Args) == 0 {
		cur := store.Get(groupKey)
		status := "Nonaktif"
		if cur.Welcome {
			status = "Aktif"
		}
		return ctx.Reply(fmt.Sprintf(
			"👋 *Pengaturan Welcome — %s*\n\n"+
				"- *Status:* `%s`\n\n"+
				"*Cara Penggunaan:*\n"+
				"- `%swelcome on` / `%swelcome off`\n"+
				"- `%swelcome set <pesan masuk>`\n"+
				"- `%swelcome bye <pesan keluar>`\n"+
				"- `%swelcome reset`\n\n"+
				"_Placeholder: `{user}`, `{group}`, `{count}`_",
			acc.Info.GroupName.Name, status, ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix,
		))
	}

	sub := strings.ToLower(strings.TrimSpace(ctx.Args[0]))
	rest := strings.TrimSpace(strings.TrimPrefix(ctx.RawArgs, ctx.Args[0]))

	switch sub {
	case "on", "enable", "aktif", "1":
		if _, err := store.Update(groupKey, func(s *storage.GroupSettings) {
			s.Welcome = true
		}); err != nil {
			return ctx.Reply("❌ Gagal menyimpan pengaturan: " + err.Error())
		}
		return ctx.Reply("✅ Fitur *Welcome & Goodbye* diaktifkan untuk grup ini.")

	case "off", "disable", "nonaktif", "0":
		if _, err := store.Update(groupKey, func(s *storage.GroupSettings) {
			s.Welcome = false
		}); err != nil {
			return ctx.Reply("❌ Gagal menyimpan pengaturan: " + err.Error())
		}
		return ctx.Reply("🛑 Fitur *Welcome & Goodbye* dinonaktifkan untuk grup ini.")

	case "set", "in", "join":
		if rest == "" {
			return ctx.Reply(fmt.Sprintf("❌ Masukkan teks sambutan.\n*Contoh:* `%swelcome set Halo {user}, selamat datang di {group}!`", ctx.BotPrefix))
		}
		if _, err := store.Update(groupKey, func(s *storage.GroupSettings) {
			s.Welcome = true
			s.WelcomeText = rest
		}); err != nil {
			return ctx.Reply("❌ Gagal menyimpan teks sambutan: " + err.Error())
		}
		return ctx.Reply("✅ Teks *Welcome* diperbarui dan fitur otomatis diaktifkan.")

	case "bye", "out", "leave", "goodbye":
		if rest == "" {
			return ctx.Reply(fmt.Sprintf("❌ Masukkan teks perpisahan.\n*Contoh:* `%swelcome bye Dadah {user}, hati-hati di jalan!`", ctx.BotPrefix))
		}
		if _, err := store.Update(groupKey, func(s *storage.GroupSettings) {
			s.Welcome = true
			s.GoodbyeText = rest
		}); err != nil {
			return ctx.Reply("❌ Gagal menyimpan teks perpisahan: " + err.Error())
		}
		return ctx.Reply("✅ Teks *Goodbye* diperbarui dan fitur otomatis diaktifkan.")

	case "reset":
		if _, err := store.Update(groupKey, func(s *storage.GroupSettings) {
			s.WelcomeText = ""
			s.GoodbyeText = ""
		}); err != nil {
			return ctx.Reply("❌ Gagal mereset teks: " + err.Error())
		}
		return ctx.Reply("🔄 Teks *Welcome & Goodbye* dikembalikan ke default.")

	default:
		return ctx.Reply(fmt.Sprintf("❌ Opsi `%s` tidak dikenali. Ketik `%swelcome` untuk panduan.", sub, ctx.BotPrefix))
	}
}
