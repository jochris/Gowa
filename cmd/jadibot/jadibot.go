package jadibot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gowa/internal/command"
	"gowa/internal/util"

	"go.mau.fi/whatsmeow/types"
)

func init() {
	command.Register(&command.Command{
		Name:    "jadibot",
		Cmd:     "jadibot",
		Categ:   "jadibot",
		Desc:    "Menjadikan nomor WhatsApp Anda sebagai sub-bot via kode pairing 8-digit",
		Alias:   []string{"serbot", "pairbot"},
		Execute: handleJadiBot,
	})

	command.Register(&command.Command{
		Name:    "stopjadibot",
		Cmd:     "stopjadibot",
		Categ:   "jadibot",
		Desc:    "Menghentikan sub-bot aktif dan menghapus sesinya",
		Alias:   []string{"stopbot", "delbot"},
		Execute: handleStopJadiBot,
	})

	command.Register(&command.Command{
		Name:    "listjadibot",
		Cmd:     "listjadibot",
		Categ:   "jadibot",
		Desc:    "Menampilkan daftar seluruh sub-bot yang sedang aktif",
		Alias:   []string{"listbot", "subbots"},
		Execute: handleListJadiBot,
	})
}

func resolveSenderPhone(ctx *command.Context) string {
	if !ctx.SenderPN.IsEmpty() && ctx.SenderPN.Server == types.DefaultUserServer {
		return CleanDigits(ctx.SenderPN.User)
	}
	if ctx.Sender.Server == types.DefaultUserServer {
		return CleanDigits(ctx.Sender.User)
	}
	if pn, err := ctx.ResolvePN(ctx.Sender); err == nil && !pn.IsEmpty() && pn.Server == types.DefaultUserServer {
		return CleanDigits(pn.User)
	}
	return ""
}

func CleanDigits(raw string) string {
	var sb strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			sb.WriteRune(r)
		}
	}
	s := sb.String()
	if strings.HasPrefix(s, "08") {
		s = "628" + strings.TrimPrefix(s, "08")
	}
	return s
}

func handleJadiBot(ctx *command.Context) error {
	if ctx.IsSubBot {
		return ctx.Reply("❌ Fitur `jadibot` hanya dapat dipanggil melalui bot utama.")
	}
	if ctx.SubBots == nil {
		return ctx.Reply("❌ Layanan sub-bot belum aktif.")
	}

	ctx.Typing()

	senderPhone := resolveSenderPhone(ctx)
	targetPhone := ""

	if strings.TrimSpace(ctx.RawArgs) != "" {
		targetPhone = CleanDigits(ctx.RawArgs)
		if len(targetPhone) < 9 || len(targetPhone) > 15 {
			return ctx.Reply(fmt.Sprintf(
				"❌ Format nomor tidak valid.\n\n*Cara Penggunaan:*\n- Nomor sendiri: `%sjadibot`\n- Dengan nomor: `%sjadibot 6281234567890`",
				ctx.BotPrefix, ctx.BotPrefix,
			))
		}
		if !ctx.IsOwner {
			if senderPhone == "" {
				return ctx.Reply("❌ Nomor WhatsApp Anda tersembunyi (LID) dan belum tersinkronisasi. Pastikan nomor pengirim terbaca oleh bot atau hubungi Owner.")
			}
			if targetPhone != senderPhone {
				return ctx.Reply("❌ Anda hanya dapat mendaftarkan nomor Anda sendiri sebagai sub-bot.")
			}
		}
	} else {
		if !ctx.IsOwner && senderPhone == "" {
			return ctx.Reply("❌ Nomor WhatsApp Anda tersembunyi (LID) dan belum tersinkronisasi. Hubungi Owner untuk bantuan pairing.")
		}
		targetPhone = senderPhone
	}

	if len(targetPhone) < 9 {
		return ctx.Reply("❌ Nomor telepon target tidak valid atau belum terdeteksi.")
	}

	baseCtx := ctx.Ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(baseCtx, 35*time.Second)
	defer cancel()

	requester := senderPhone
	if requester == "" {
		requester = ctx.Sender.User
	}

	code, err := ctx.SubBots.StartPairing(reqCtx, targetPhone, requester)
	if err != nil {
		return ctx.Reply("❌ Gagal memulai jadibot: " + err.Error())
	}

	reply := fmt.Sprintf(
		"🤖 *Kode Pairing JadiBot*\n\n"+
			"- *Nomor:* `+%s`\n"+
			"- *Kode Pairing:* `%s`\n\n"+
			"*Langkah menautkan:*\n"+
			"1. Buka WhatsApp di HP nomor tersebut\n"+
			"2. Masuk ke *Perangkat Tertaut* > *Tautkan Perangkat*\n"+
			"3. Pilih *Tautkan dengan nomor telepon saja*\n"+
			"4. Masukkan kode 8 digit di atas\n\n"+
			"_Kode berlaku 2 menit. Setelah terhubung, semua perintah bot langsung aktif (gunakan `%sstopjadibot` untuk berhenti, `%sself`/`%spublic` untuk ubah mode)._",
		targetPhone, code, ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix,
	)

	return ctx.Reply(reply)
}

func handleStopJadiBot(ctx *command.Context) error {
	if ctx.SubBots == nil {
		return ctx.Reply("❌ Layanan sub-bot belum aktif.")
	}

	if ctx.IsSubBot {
		if !ctx.IsOwner {
			return ctx.Reply("❌ Hanya pemilik sub-bot ini yang dapat menghentikannya.")
		}
		subPhone := ctx.SubBotID
		util.WarnErr("JadiBot", "Gagal mengirim pemberitahuan stop sub-bot", ctx.Reply(fmt.Sprintf("🛑 Sub-bot `+%s` akan dihentikan dan sesinya dihapus.", subPhone)))
		go func() {
			time.Sleep(500 * time.Millisecond)
			util.WarnErr("JadiBot", "Gagal menghentikan sub-bot "+subPhone, ctx.SubBots.Stop(subPhone, true))
		}()
		return nil
	}

	senderPhone := resolveSenderPhone(ctx)
	targetPhone := senderPhone

	if strings.TrimSpace(ctx.RawArgs) != "" {
		argPhone := CleanDigits(ctx.RawArgs)
		if len(argPhone) < 9 {
			return ctx.Reply(fmt.Sprintf("❌ Format nomor tidak valid.\n*Penggunaan:* `%sstopjadibot [nomor]`", ctx.BotPrefix))
		}
		if !ctx.IsOwner && argPhone != senderPhone {
			return ctx.Reply("❌ Anda hanya dapat menghentikan sub-bot milik Anda sendiri.")
		}
		targetPhone = argPhone
	}

	if targetPhone == "" {
		return ctx.Reply(fmt.Sprintf("❌ Nomor tidak terdeteksi.\n*Penggunaan:* `%sstopjadibot 628xxxxxxxxxx`", ctx.BotPrefix))
	}

	found := false
	for _, sb := range ctx.SubBots.List() {
		if sb.Phone == targetPhone {
			found = true
			break
		}
	}
	if !found {
		return ctx.Reply(fmt.Sprintf("❌ Sub-bot `+%s` tidak ditemukan atau sedang tidak aktif.", targetPhone))
	}

	if err := ctx.SubBots.Stop(targetPhone, true); err != nil {
		return ctx.Reply("❌ Gagal menghentikan sub-bot: " + err.Error())
	}

	return ctx.Reply(fmt.Sprintf("✅ Sub-bot `+%s` berhasil dihentikan dan sesinya telah dihapus.", targetPhone))
}

func handleListJadiBot(ctx *command.Context) error {
	if ctx.SubBots == nil {
		return ctx.Reply("❌ Layanan sub-bot belum aktif.")
	}

	list := ctx.SubBots.List()
	maxBots := ctx.SubBots.MaxSubBots()

	if len(list) == 0 {
		return ctx.Reply(fmt.Sprintf("🤖 *Daftar Sub-Bot (0/%d)*\n\nBelum ada sub-bot yang aktif.\nKetik `%sjadibot` untuk mulai.", maxBots, ctx.BotPrefix))
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("🤖 *Daftar Sub-Bot Aktif (%d/%d)*\n\n", len(list), maxBots))
	for i, item := range list {
		status := "⏳ Pairing"
		if item.Connected {
			status = "🟢 Online"
		} else if item.Paired {
			status = "🟡 Reconnecting"
		}

		mode := "self"
		if item.IsPublic {
			mode = "public"
		}

		uptime := time.Since(item.StartedAt).Truncate(time.Second)
		sb.WriteString(fmt.Sprintf("%d. `+%s` | %s | `%s` | %s\n", i+1, item.Phone, status, mode, uptime))
	}

	return ctx.Reply(strings.TrimSpace(sb.String()))
}
