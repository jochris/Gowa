package owner

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"gowa/internal/command"
)

var groupInviteCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{10,}$`)

func init() {
	command.Register(&command.Command{
		Name:    "join",
		Cmd:     "join",
		Categ:   "owner",
		Desc:    "Gabung grup WhatsApp lewat link undangan (Khusus Owner)",
		Alias:   []string{"joingc", "joingroup"},
		Execute: handleJoinGroup,
	})
}

func ParseGroupInviteCode(input string) (string, bool) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", false
	}

	// Accept a bare invite code as well as the full WhatsApp invite URL.
	if groupInviteCodePattern.MatchString(input) {
		return input, true
	}

	if !strings.Contains(input, "://") {
		input = "https://" + input
	}
	u, err := url.Parse(input)
	if err != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host != "chat.whatsapp.com" && host != "www.chat.whatsapp.com" {
		return "", false
	}
	code := strings.Trim(strings.TrimSpace(u.Path), "/")
	if idx := strings.Index(code, "/"); idx >= 0 {
		code = code[:idx]
	}
	if !groupInviteCodePattern.MatchString(code) {
		return "", false
	}
	return code, true
}

func handleJoinGroup(ctx *command.Context) error {
	if !ctx.IsOwner || ctx.IsSubBot {
		return nil
	}

	code, ok := ParseGroupInviteCode(ctx.RawArgs)
	if !ok {
		return ctx.Reply(fmt.Sprintf("❌ Link grup tidak valid.\n*Contoh:* `%sjoin https://chat.whatsapp.com/xxxxxxxxxxxx`", ctx.BotPrefix))
	}

	ctx.Typing()
	baseCtx := ctx.Ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	opCtx, cancel := context.WithTimeout(baseCtx, 30*time.Second)
	defer cancel()

	info, infoErr := ctx.Client.GetGroupInfoFromLink(opCtx, code)
	jid, err := ctx.Client.JoinGroupWithLink(opCtx, code)
	if err != nil {
		return ctx.Reply("❌ Gagal gabung grup: " + err.Error())
	}

	name := ""
	members := 0
	if infoErr == nil && info != nil {
		name = strings.TrimSpace(info.GroupName.Name)
		members = len(info.Participants)
		if members == 0 {
			members = info.ParticipantCount
		}
		if jid.IsEmpty() {
			jid = info.JID
		}
	}
	if name == "" {
		name = "Grup WhatsApp"
	}

	// JoinGroupWithLink also returns a JID when the group requires admin
	// approval. Verify participation so the reply does not claim a join that
	// is still only a membership request.
	joined := false
	if groups, err := ctx.Client.GetJoinedGroups(opCtx); err == nil {
		for _, g := range groups {
			if g.JID.ToNonAD() == jid.ToNonAD() {
				joined = true
				if strings.TrimSpace(g.GroupName.Name) != "" {
					name = strings.TrimSpace(g.GroupName.Name)
				}
				if len(g.Participants) > 0 {
					members = len(g.Participants)
				}
				break
			}
		}
	}

	if !joined {
		return ctx.Reply(fmt.Sprintf("⏳ Permintaan gabung ke *%s* sudah dikirim. Grup ini butuh persetujuan admin.\n- *JID:* `%s`", name, jid.ToNonAD().String()))
	}
	if members > 0 {
		return ctx.Reply(fmt.Sprintf("✅ Berhasil gabung ke *%s*\n- *Anggota:* %d\n- *JID:* `%s`", name, members, jid.ToNonAD().String()))
	}
	return ctx.Reply(fmt.Sprintf("✅ Berhasil gabung ke *%s*\n- *JID:* `%s`", name, jid.ToNonAD().String()))
}
