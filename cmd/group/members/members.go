package members

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gowa/cmd/group/shared"
	"gowa/internal/command"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

func init() {
	command.Register(&command.Command{
		Name:    "kick",
		Cmd:     "kick",
		Categ:   "group",
		Desc:    "Mengeluarkan anggota dari grup via reply, tag, atau nomor (Admin / Owner)",
		Alias:   []string{"remove"},
		Execute: handleKick,
	})

	command.Register(&command.Command{
		Name:    "add",
		Cmd:     "add",
		Categ:   "group",
		Desc:    "Menambahkan anggota ke grup via nomor HP (Admin / Owner)",
		Alias:   nil,
		Execute: handleAdd,
	})

	command.Register(&command.Command{
		Name:    "promote",
		Cmd:     "promote",
		Categ:   "group",
		Desc:    "Menaikkan anggota menjadi admin grup via reply, tag, atau nomor (Admin / Owner)",
		Alias:   []string{"jadiadmin"},
		Execute: handlePromote,
	})

	command.Register(&command.Command{
		Name:    "demote",
		Cmd:     "demote",
		Categ:   "group",
		Desc:    "Menurunkan admin menjadi anggota biasa via reply, tag, atau nomor (Admin / Owner)",
		Alias:   []string{"unadmin"},
		Execute: handleDemote,
	})
}

func handleKick(ctx *command.Context) error {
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

	rawTargets := shared.ResolveTargetJIDs(ctx, acc.Info, false)
	if len(rawTargets) == 0 {
		return ctx.Reply(fmt.Sprintf("*Cara Penggunaan:*\n- Balas pesan target: `%skick`\n- Tag target: `%skick @user`\n- Nomor: `%skick 628xxxxxxxx`", ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix))
	}

	var targets []types.JID
	for _, t := range rawTargets {
		if t.User == acc.BotID.User || (acc.BotLID.User != "" && t.User == acc.BotLID.User) {
			return ctx.Reply("❌ Bot tidak dapat mengeluarkan dirinya sendiri.")
		}
		if p, ok := shared.FindParticipant(acc.Info, t); ok && p.IsSuperAdmin {
			return ctx.Reply("❌ Tidak dapat mengeluarkan pembuat grup.")
		}
		targets = append(targets, t)
	}

	baseCtx := ctx.Ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	opCtx, cancel := context.WithTimeout(baseCtx, 20*time.Second)
	defer cancel()

	res, err := ctx.Client.UpdateGroupParticipants(opCtx, ctx.Chat, targets, whatsmeow.ParticipantChangeRemove)
	if err != nil {
		return ctx.Reply("❌ Gagal mengeluarkan anggota: " + err.Error())
	}

	var mentions []string
	var okTags []string
	var failNotes []string
	for _, r := range res {
		j := r.JID.ToNonAD()
		if r.Error != 0 {
			failNotes = append(failNotes, fmt.Sprintf("@%s (kode %d)", j.User, r.Error))
		} else {
			okTags = append(okTags, "@"+j.User)
		}
		mentions = append(mentions, j.String())
	}

	var sb strings.Builder
	if len(okTags) > 0 {
		sb.WriteString("✅ Berhasil mengeluarkan: " + strings.Join(okTags, ", "))
	}
	if len(failNotes) > 0 {
		if sb.Len() > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString("⚠️ Gagal: " + strings.Join(failNotes, ", "))
	}
	if sb.Len() == 0 {
		sb.WriteString("✅ Permintaan selesai diproses.")
	}

	return ctx.ReplyWithMentions(sb.String(), mentions...)
}

func handleAdd(ctx *command.Context) error {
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

	targets := shared.ResolveTargetJIDs(ctx, acc.Info, true)
	if len(targets) == 0 {
		return ctx.Reply(fmt.Sprintf("*Cara Penggunaan:* `%sadd 6281234567890`", ctx.BotPrefix))
	}

	var validPN []types.JID
	for _, t := range targets {
		if t.Server == types.DefaultUserServer {
			validPN = append(validPN, t)
		}
	}
	if len(validPN) == 0 {
		return ctx.Reply("❌ Nomor telepon target tidak valid. Gunakan format nomor internasional (contoh: `6281234567890`).")
	}

	baseCtx := ctx.Ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	opCtx, cancel := context.WithTimeout(baseCtx, 20*time.Second)
	defer cancel()

	res, err := ctx.Client.UpdateGroupParticipants(opCtx, ctx.Chat, validPN, whatsmeow.ParticipantChangeAdd)
	if err != nil {
		return ctx.Reply("❌ Gagal menambahkan anggota: " + err.Error())
	}

	var mentions []string
	var okTags []string
	var failNotes []string
	for _, r := range res {
		j := r.JID.ToNonAD()
		mentions = append(mentions, j.String())
		switch r.Error {
		case 0:
			okTags = append(okTags, "@"+j.User)
		case 403:
			failNotes = append(failNotes, fmt.Sprintf("@%s (privasi memblokir penambahan otomatis)", j.User))
		case 409:
			failNotes = append(failNotes, fmt.Sprintf("@%s (sudah berada di dalam grup)", j.User))
		default:
			failNotes = append(failNotes, fmt.Sprintf("@%s (kode %d)", j.User, r.Error))
		}
	}

	var sb strings.Builder
	if len(okTags) > 0 {
		sb.WriteString("✅ Berhasil menambahkan: " + strings.Join(okTags, ", "))
	}
	if len(failNotes) > 0 {
		if sb.Len() > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString("⚠️ Tidak dapat ditambahkan: " + strings.Join(failNotes, ", "))
	}
	if sb.Len() == 0 {
		sb.WriteString("✅ Permintaan selesai diproses.")
	}

	return ctx.ReplyWithMentions(sb.String(), mentions...)
}

func handlePromote(ctx *command.Context) error {
	return updateAdminRole(ctx, whatsmeow.ParticipantChangePromote, "mempromosikan menjadi admin", "promote")
}

func handleDemote(ctx *command.Context) error {
	return updateAdminRole(ctx, whatsmeow.ParticipantChangeDemote, "menurunkan dari admin", "demote")
}

func updateAdminRole(ctx *command.Context, action whatsmeow.ParticipantChange, label, cmdName string) error {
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

	targets := shared.ResolveTargetJIDs(ctx, acc.Info, false)
	if len(targets) == 0 {
		return ctx.Reply(fmt.Sprintf("*Cara Penggunaan:*\n- Balas pesan target: `%s%s`\n- Tag target: `%s%s @user`", ctx.BotPrefix, cmdName, ctx.BotPrefix, cmdName))
	}

	if action == whatsmeow.ParticipantChangeDemote {
		for _, t := range targets {
			if p, ok := shared.FindParticipant(acc.Info, t); ok && p.IsSuperAdmin {
				return ctx.Reply("❌ Tidak dapat menurunkan pembuat grup.")
			}
		}
	}

	baseCtx := ctx.Ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	opCtx, cancel := context.WithTimeout(baseCtx, 20*time.Second)
	defer cancel()

	res, err := ctx.Client.UpdateGroupParticipants(opCtx, ctx.Chat, targets, action)
	if err != nil {
		return ctx.Reply(fmt.Sprintf("❌ Gagal %s: %v", label, err))
	}

	var mentions []string
	var okTags []string
	for _, r := range res {
		j := r.JID.ToNonAD()
		if r.Error == 0 {
			okTags = append(okTags, "@"+j.User)
			mentions = append(mentions, j.String())
		}
	}

	if len(okTags) == 0 {
		return ctx.Reply(fmt.Sprintf("❌ Gagal %s target.", label))
	}

	return ctx.ReplyWithMentions(fmt.Sprintf("✅ Berhasil %s: %s", label, strings.Join(okTags, ", ")), mentions...)
}
