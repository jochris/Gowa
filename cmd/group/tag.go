package group

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gowa/internal/command"

	"go.mau.fi/whatsmeow"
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
	acc, err := FetchGroupAccess(ctx)
	if err != nil {
		return ctx.Reply("❌ " + err.Error())
	}
	if !acc.SenderIsAdmin {
		return ctx.Reply("❌ Perintah ini hanya untuk admin grup atau owner bot.")
	}

	mentions := CollectAllMentions(acc.Info)
	text := strings.TrimSpace(ctx.RawArgs)
	quoted := ctx.GetQuotedMessage()
	if media, ok := DetectQuotedMedia(quoted); ok {
		return sendHidetagMedia(ctx, quoted, media, text, mentions)
	}
	if text == "" && quoted != nil {
		text = extractTextFromQuoted(quoted)
	}
	if text == "" {
		text = "\u200e"
	}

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
	acc, err := FetchGroupAccess(ctx)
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

type QuotedMediaKind string

const (
	QuotedMediaImage QuotedMediaKind = "image"
	QuotedMediaVideo QuotedMediaKind = "video"
	QuotedMediaAudio QuotedMediaKind = "audio"
)

type QuotedMedia struct {
	Kind     QuotedMediaKind
	Mimetype string
	Caption  string
	PTT      bool
	Seconds  uint32
}

func DetectQuotedMedia(msg *waProto.Message) (*QuotedMedia, bool) {
	msg = command.UnwrapMessage(msg)
	if msg == nil {
		return nil, false
	}
	if img := msg.GetImageMessage(); img != nil {
		return &QuotedMedia{Kind: QuotedMediaImage, Mimetype: img.GetMimetype(), Caption: img.GetCaption()}, true
	}
	if vid := msg.GetVideoMessage(); vid != nil {
		return &QuotedMedia{Kind: QuotedMediaVideo, Mimetype: vid.GetMimetype(), Caption: vid.GetCaption(), Seconds: vid.GetSeconds()}, true
	}
	if aud := msg.GetAudioMessage(); aud != nil {
		return &QuotedMedia{Kind: QuotedMediaAudio, Mimetype: aud.GetMimetype(), PTT: aud.GetPTT(), Seconds: aud.GetSeconds()}, true
	}
	return nil, false
}

func sendHidetagMedia(ctx *command.Context, quoted *waProto.Message, media *QuotedMedia, caption string, mentions []string) error {
	if caption == "" {
		caption = strings.TrimSpace(media.Caption)
	}
	data, err := ctx.DownloadMedia(quoted)
	if err != nil {
		return ctx.Reply("❌ Gagal mengunduh media: " + err.Error())
	}
	ci := &waProto.ContextInfo{MentionedJID: mentions}
	msg := &waProto.Message{}
	switch media.Kind {
	case QuotedMediaImage:
		resp, err := ctx.UploadMedia(data, whatsmeow.MediaImage, "gambar", 60*time.Second)
		if err != nil {
			return ctx.Reply("❌ " + err.Error())
		}
		mime := media.Mimetype
		if mime == "" {
			mime = "image/jpeg"
		}
		msg.ImageMessage = &waProto.ImageMessage{
			Caption: proto.String(caption), Mimetype: proto.String(mime),
			URL: &resp.URL, DirectPath: &resp.DirectPath, MediaKey: resp.MediaKey,
			FileEncSHA256: resp.FileEncSHA256, FileSHA256: resp.FileSHA256,
			FileLength: &resp.FileLength, ContextInfo: ci,
		}
	case QuotedMediaVideo:
		resp, err := ctx.UploadMedia(data, whatsmeow.MediaVideo, "video", 90*time.Second)
		if err != nil {
			return ctx.Reply("❌ " + err.Error())
		}
		mime := media.Mimetype
		if mime == "" {
			mime = "video/mp4"
		}
		msg.VideoMessage = &waProto.VideoMessage{
			Caption: proto.String(caption), Mimetype: proto.String(mime),
			URL: &resp.URL, DirectPath: &resp.DirectPath, MediaKey: resp.MediaKey,
			FileEncSHA256: resp.FileEncSHA256, FileSHA256: resp.FileSHA256,
			FileLength: &resp.FileLength, Seconds: proto.Uint32(media.Seconds), ContextInfo: ci,
		}
	case QuotedMediaAudio:
		resp, err := ctx.UploadMedia(data, whatsmeow.MediaAudio, "audio", 60*time.Second)
		if err != nil {
			return ctx.Reply("❌ " + err.Error())
		}
		mime := media.Mimetype
		if mime == "" {
			mime = "audio/ogg; codecs=opus"
		}
		msg.AudioMessage = &waProto.AudioMessage{
			Mimetype: proto.String(mime), PTT: proto.Bool(media.PTT),
			URL: &resp.URL, DirectPath: &resp.DirectPath, MediaKey: resp.MediaKey,
			FileEncSHA256: resp.FileEncSHA256, FileSHA256: resp.FileSHA256,
			FileLength: &resp.FileLength, Seconds: proto.Uint32(media.Seconds), ContextInfo: ci,
		}
	default:
		return ctx.Reply("❌ Media tidak didukung.")
	}
	if err := ctx.SendInternal(ctx.Chat, msg); err != nil {
		return ctx.Reply("❌ Gagal mengirim hidetag: " + err.Error())
	}
	return nil
}
