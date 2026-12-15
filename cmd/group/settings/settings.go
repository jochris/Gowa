package settings

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gowa/cmd/group/shared"
	"gowa/internal/command"
	"gowa/internal/storage"
)

func init() {
	command.Register(&command.Command{
		Name:    "group",
		Cmd:     "group",
		Categ:   "group",
		Desc:    "Atur grup: open, close, lock, unlock, name, desc, pp (Admin / Owner)",
		Alias:   []string{"gc", "grup"},
		Execute: handleGroupControl,
	})

	command.Register(&command.Command{
		Name:    "linkgc",
		Cmd:     "linkgc",
		Categ:   "group",
		Desc:    "Ambil atau reset link undangan grup (Admin / Owner)",
		Alias:   []string{"linkgrup", "invite", "revoke"},
		Execute: handleLinkGC,
	})

	command.Register(&command.Command{
		Name:    "infogc",
		Cmd:     "infogc",
		Categ:   "group",
		Desc:    "Menampilkan informasi lengkap grup saat ini",
		Alias:   []string{"groupinfo", "gcinfo"},
		Execute: handleInfoGC,
	})
}

func handleGroupControl(ctx *command.Context) error {
	acc, err := shared.FetchGroupAccess(ctx)
	if err != nil {
		return ctx.Reply("❌ " + err.Error())
	}
	if !acc.SenderIsAdmin {
		return ctx.Reply("❌ Perintah ini hanya untuk admin grup atau owner bot.")
	}
	if !acc.BotIsAdmin {
		return ctx.Reply("❌ Jadikan bot sebagai admin grup terlebih dahulu.")
	}

	if len(ctx.Args) == 0 {
		return ctx.Reply(fmt.Sprintf(
			"*Pengaturan Grup (%sgroup):*\n"+
				"- `%sgroup open` — Buka chat grup untuk semua anggota\n"+
				"- `%sgroup close` — Tutup chat grup (hanya admin)\n"+
				"- `%sgroup lock` — Kunci edit info grup (hanya admin)\n"+
				"- `%sgroup unlock` — Buka edit info grup untuk semua anggota\n"+
				"- `%sgroup name <nama baru>` — Ubah nama grup\n"+
				"- `%sgroup desc <deskripsi>` — Ubah deskripsi grup\n"+
				"- `%sgroup pp` (balas foto) — Ubah foto profil grup",
			ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix,
		))
	}

	action := strings.ToLower(strings.TrimSpace(ctx.Args[0]))
	rest := strings.TrimSpace(strings.TrimPrefix(ctx.RawArgs, ctx.Args[0]))

	baseCtx := ctx.Ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	opCtx, cancel := context.WithTimeout(baseCtx, 20*time.Second)
	defer cancel()

	switch action {
	case "open", "buka":
		if err := ctx.Client.SetGroupAnnounce(opCtx, ctx.Chat, false); err != nil {
			return ctx.Reply("❌ Gagal membuka grup: " + err.Error())
		}
		return ctx.Reply("🔓 Grup berhasil *dibuka*. Semua anggota kini dapat mengirim pesan.")

	case "close", "tutup":
		if err := ctx.Client.SetGroupAnnounce(opCtx, ctx.Chat, true); err != nil {
			return ctx.Reply("❌ Gagal menutup grup: " + err.Error())
		}
		return ctx.Reply("🔒 Grup berhasil *ditutup*. Hanya admin yang dapat mengirim pesan.")

	case "lock", "kunci":
		if err := ctx.Client.SetGroupLocked(opCtx, ctx.Chat, true); err != nil {
			return ctx.Reply("❌ Gagal mengunci info grup: " + err.Error())
		}
		return ctx.Reply("🔐 Pengaturan info grup *dikunci* (hanya admin yang dapat mengedit).")

	case "unlock", "bukakunci":
		if err := ctx.Client.SetGroupLocked(opCtx, ctx.Chat, false); err != nil {
			return ctx.Reply("❌ Gagal membuka kunci info grup: " + err.Error())
		}
		return ctx.Reply("🔓 Pengaturan info grup *dibuka* (semua anggota dapat mengedit).")

	case "name", "nama", "subject":
		if rest == "" {
			return ctx.Reply(fmt.Sprintf("❌ Masukkan nama grup baru.\n*Contoh:* `%sgroup name Grup Mabar`", ctx.BotPrefix))
		}
		if err := ctx.Client.SetGroupName(opCtx, ctx.Chat, rest); err != nil {
			return ctx.Reply("❌ Gagal mengubah nama grup: " + err.Error())
		}
		return ctx.Reply(fmt.Sprintf("✅ Nama grup berhasil diubah menjadi *%s*.", rest))

	case "desc", "deskripsi", "topic":
		if rest == "" {
			return ctx.Reply(fmt.Sprintf("❌ Masukkan deskripsi grup baru.\n*Contoh:* `%sgroup desc Dilarang spam!`", ctx.BotPrefix))
		}
		if err := ctx.Client.SetGroupDescription(opCtx, ctx.Chat, rest); err != nil {
			return ctx.Reply("❌ Gagal mengubah deskripsi grup: " + err.Error())
		}
		return ctx.Reply("✅ Deskripsi grup berhasil diperbarui.")

	case "pp", "photo", "foto":
		target := ctx.GetQuotedMessage()
		if target == nil && ctx.Event != nil {
			target = command.UnwrapMessage(ctx.Event.Message)
		}
		if target == nil || target.GetImageMessage() == nil {
			return ctx.Reply(fmt.Sprintf("❌ Balas foto dengan `%sgroup pp` untuk mengubah foto profil grup.", ctx.BotPrefix))
		}
		imgBytes, err := ctx.DownloadMedia(target)
		if err != nil {
			return ctx.Reply("❌ Gagal mengunduh foto: " + err.Error())
		}
		if _, err := ctx.Client.SetGroupPhoto(opCtx, ctx.Chat, imgBytes); err != nil {
			return ctx.Reply("❌ Gagal mengubah foto profil grup: " + err.Error())
		}
		return ctx.Reply("✅ Foto profil grup berhasil diperbarui.")

	default:
		return ctx.Reply(fmt.Sprintf("❌ Opsi `%s` tidak dikenali. Ketik `%sgroup` untuk melihat daftar opsi.", action, ctx.BotPrefix))
	}
}

func handleLinkGC(ctx *command.Context) error {
	acc, err := shared.FetchGroupAccess(ctx)
	if err != nil {
		return ctx.Reply("❌ " + err.Error())
	}
	if !acc.SenderIsAdmin {
		return ctx.Reply("❌ Perintah ini hanya untuk admin grup atau owner bot.")
	}
	if !acc.BotIsAdmin {
		return ctx.Reply("❌ Jadikan bot sebagai admin grup terlebih dahulu.")
	}

	reset := strings.EqualFold(ctx.Command, "revoke")
	if len(ctx.Args) > 0 {
		arg := strings.ToLower(ctx.Args[0])
		if arg == "reset" || arg == "revoke" || arg == "new" {
			reset = true
		}
	}

	baseCtx := ctx.Ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	opCtx, cancel := context.WithTimeout(baseCtx, 15*time.Second)
	defer cancel()

	link, err := ctx.Client.GetGroupInviteLink(opCtx, ctx.Chat, reset)
	if err != nil {
		return ctx.Reply("❌ Gagal mengambil link undangan grup: " + err.Error())
	}

	title := "🔗 *Link Undangan Grup*"
	if reset {
		title = "🔄 *Link Undangan Grup (Baru / Direset)*"
	}

	return ctx.Reply(fmt.Sprintf("%s\n\n- *Grup:* %s\n- *Link:* %s", title, acc.Info.GroupName.Name, link))
}

func handleInfoGC(ctx *command.Context) error {
	acc, err := shared.FetchGroupAccess(ctx)
	if err != nil {
		return ctx.Reply("❌ " + err.Error())
	}

	info := acc.Info
	adminCount := 0
	for _, p := range info.Participants {
		if p.IsAdmin || p.IsSuperAdmin {
			adminCount++
		}
	}

	chatStatus := "Terbuka (Semua Anggota)"
	if info.IsAnnounce {
		chatStatus = "Tertutup (Khusus Admin)"
	}

	editStatus := "Semua Anggota"
	if info.IsLocked {
		editStatus = "Khusus Admin"
	}

	welcomeStatus := "Nonaktif"
	if ctx.Config != nil {
		if storage.GetGroupStore(ctx.Config.DBPath).Get(ctx.Chat.ToNonAD().String()).Welcome {
			welcomeStatus = "Aktif"
		}
	}

	var sb strings.Builder
	sb.WriteString("📋 *Informasi Grup*\n\n")
	sb.WriteString(fmt.Sprintf("- *Nama:* %s\n", info.GroupName.Name))
	sb.WriteString(fmt.Sprintf("- *ID:* `%s`\n", info.JID.String()))
	if !info.OwnerJID.IsEmpty() {
		sb.WriteString(fmt.Sprintf("- *Pembuat:* @%s\n", info.OwnerJID.User))
	}
	if !info.GroupCreated.IsZero() {
		sb.WriteString(fmt.Sprintf("- *Dibuat:* %s\n", info.GroupCreated.Format("02 Jan 2006 15:04")))
	}
	sb.WriteString(fmt.Sprintf("- *Anggota:* %d (%d admin)\n", len(info.Participants), adminCount))
	sb.WriteString(fmt.Sprintf("- *Status Chat:* %s\n", chatStatus))
	sb.WriteString(fmt.Sprintf("- *Edit Info:* %s\n", editStatus))
	sb.WriteString(fmt.Sprintf("- *Welcome:* %s", welcomeStatus))
	if desc := strings.TrimSpace(info.GroupTopic.Topic); desc != "" {
		if len(desc) > 500 {
			desc = desc[:500] + "..."
		}
		sb.WriteString(fmt.Sprintf("\n\n*Deskripsi:*\n%s", desc))
	}

	if !info.OwnerJID.IsEmpty() {
		return ctx.ReplyWithMentions(sb.String(), info.OwnerJID.ToNonAD().String())
	}
	return ctx.Reply(sb.String())
}
