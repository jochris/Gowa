package tag

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gowa/cmd/group/shared"
	"gowa/internal/command"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func init() {
	command.Register(&command.Command{
		Name:    "hidetag",
		Cmd:     "hidetag",
		Categ:   "group",
		Desc:    "Mention seluruh anggota grup secara tersembunyi (Admin / Owner)",
		Alias:   []string{"ht", "h"},
		Execute: handleHidetag,
	})

	command.Register(&command.Command{
		Name:    "tagall",
		Cmd:     "tagall",
		Categ:   "group",
		Desc:    "Mention seluruh anggota grup dengan daftar bernomor (Admin / Owner)",
		Alias:   []string{"everyone", "all"},
		Execute: handleTagAll,
	})
}

func handleHidetag(ctx *command.Context) error {
	acc, err := shared.FetchGroupAccess(ctx)
	if err != nil {
		return ctx.Reply("❌ " + err.Error())
	}
	if !acc.SenderIsAdmin {
		return ctx.Reply("❌ Perintah ini hanya untuk admin grup atau owner bot.")
	}

	text := strings.TrimSpace(ctx.RawArgs)
	if text == "" {
		if quoted := ctx.GetQuotedMessage(); quoted != nil {
			text = extractTextFromQuoted(quoted)
		}
	}
	if text == "" {
		text = "📢 Pengumuman Grup"
	}

	mentions := shared.CollectAllMentions(acc.Info)
	msg := &waProto.Message{
		ExtendedTextMessage: &waProto.ExtendedTextMessage{
			Text: proto.String(text),
			ContextInfo: &waProto.ContextInfo{
				MentionedJID: mentions,
			},
		},
	}

	baseCtx := ctx.Ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	sendCtx, cancel := context.WithTimeout(baseCtx, 30*time.Second)
	defer cancel()

	resp, err := ctx.Client.SendMessage(sendCtx, ctx.Chat.ToNonAD(), msg)
	if err != nil {
		return ctx.Reply("❌ Gagal mengirim hidetag: " + err.Error())
	}
	if ctx.SentCache != nil && resp.ID != "" {
		ctx.SentCache.Add(string(resp.ID))
	}
	return nil
}

func handleTagAll(ctx *command.Context) error {
	acc, err := shared.FetchGroupAccess(ctx)
	if err != nil {
		return ctx.Reply("❌ " + err.Error())
	}
	if !acc.SenderIsAdmin {
		return ctx.Reply("❌ Perintah ini hanya untuk admin grup atau owner bot.")
	}

	header := strings.TrimSpace(ctx.RawArgs)
	if header == "" {
		if quoted := ctx.GetQuotedMessage(); quoted != nil {
			header = extractTextFromQuoted(quoted)
		}
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("📢 *Tag All — %s*\n", acc.Info.GroupName.Name))
	if header != "" {
		sb.WriteString(fmt.Sprintf("\n%s\n", header))
	}
	sb.WriteString(fmt.Sprintf("\n*Total Anggota:* %d\n\n", len(acc.Info.Participants)))

	mentions := make([]string, 0, len(acc.Info.Participants))
	for i, p := range acc.Info.Participants {
		j := p.JID.ToNonAD()
		if j.IsEmpty() && !p.PhoneNumber.IsEmpty() {
			j = p.PhoneNumber.ToNonAD()
		}
		if j.IsEmpty() {
			continue
		}
		mentions = append(mentions, j.String())
		role := ""
		if p.IsSuperAdmin {
			role = " 👑"
		} else if p.IsAdmin {
			role = " 🛡️"
		}
		sb.WriteString(fmt.Sprintf("%d. @%s%s\n", i+1, j.User, role))
	}

	return ctx.ReplyWithMentions(strings.TrimSpace(sb.String()), mentions...)
}

func extractTextFromQuoted(msg *waProto.Message) string {
	if msg == nil {
		return ""
	}
	if c := msg.GetConversation(); c != "" {
		return strings.TrimSpace(c)
	}
	if ext := msg.GetExtendedTextMessage(); ext != nil && ext.GetText() != "" {
		return strings.TrimSpace(ext.GetText())
	}
	if img := msg.GetImageMessage(); img != nil && img.GetCaption() != "" {
		return strings.TrimSpace(img.GetCaption())
	}
	if vid := msg.GetVideoMessage(); vid != nil && vid.GetCaption() != "" {
		return strings.TrimSpace(vid.GetCaption())
	}
	if doc := msg.GetDocumentMessage(); doc != nil && doc.GetCaption() != "" {
		return strings.TrimSpace(doc.GetCaption())
	}
	return ""
}
