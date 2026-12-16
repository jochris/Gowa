package command

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

var (
	ErrNoQuotedMessage = errors.New("tidak ada pesan yang di-reply")
	ErrNoMediaFound    = errors.New("tidak ditemukan lampiran media pada pesan")
)

func (c *Context) React(emoji string) error {
	senderJID := c.Sender
	if !c.IsGroup {
		senderJID = types.EmptyJID
	}
	return c.ReactTo(c.Event.Info.ID, senderJID, emoji)
}

func (c *Context) ReactTo(targetID types.MessageID, targetSender types.JID, emoji string) error {
	reactionMsg := c.Client.BuildReaction(c.Chat, targetSender, targetID, emoji)
	return c.SendInternal(c.Chat, reactionMsg)
}

func (c *Context) MarkRead() error {
	ctx := c.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	markCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	senderJID := c.Sender
	if !c.IsGroup {
		senderJID = types.EmptyJID
	}

	return c.Client.MarkRead(markCtx, []types.MessageID{c.Event.Info.ID}, c.Event.Info.Timestamp, c.Chat, senderJID)
}

func (c *Context) Revoke(targetID types.MessageID, targetSender types.JID) error {
	revokeMsg := c.Client.BuildRevoke(c.Chat, targetSender, targetID)
	return c.SendInternal(c.Chat, revokeMsg)
}

func (c *Context) DownloadMedia(msg *waProto.Message) ([]byte, error) {
	if msg == nil {
		return nil, ErrNoMediaFound
	}

	ctx := c.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	dlCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	if img := msg.GetImageMessage(); img != nil {
		return c.Client.Download(dlCtx, img)
	}
	if vid := msg.GetVideoMessage(); vid != nil {
		return c.Client.Download(dlCtx, vid)
	}
	if aud := msg.GetAudioMessage(); aud != nil {
		return c.Client.Download(dlCtx, aud)
	}
	if doc := msg.GetDocumentMessage(); doc != nil {
		return c.Client.Download(dlCtx, doc)
	}
	if st := msg.GetStickerMessage(); st != nil {
		return c.Client.Download(dlCtx, st)
	}

	return nil, ErrNoMediaFound
}

func (c *Context) DownloadQuotedMedia() ([]byte, error) {
	quoted := c.GetQuotedMessage()
	if quoted == nil {
		return nil, ErrNoQuotedMessage
	}
	return c.DownloadMedia(quoted)
}

func UnwrapMessage(msg *waProto.Message) *waProto.Message {
	if msg == nil {
		return nil
	}
	if ep := msg.GetEphemeralMessage(); ep != nil && ep.GetMessage() != nil {
		return UnwrapMessage(ep.GetMessage())
	}
	if vo := msg.GetViewOnceMessage(); vo != nil && vo.GetMessage() != nil {
		return UnwrapMessage(vo.GetMessage())
	}
	if vom := msg.GetViewOnceMessageV2(); vom != nil && vom.GetMessage() != nil {
		return UnwrapMessage(vom.GetMessage())
	}
	if doc := msg.GetDocumentWithCaptionMessage(); doc != nil && doc.GetMessage() != nil {
		return UnwrapMessage(doc.GetMessage())
	}
	return msg
}

func (c *Context) GetContextInfo() *waProto.ContextInfo {
	if c.Event == nil || c.Event.Message == nil {
		return nil
	}
	msg := UnwrapMessage(c.Event.Message)
	if msg == nil {
		return nil
	}
	if ext := msg.GetExtendedTextMessage(); ext != nil && ext.GetContextInfo() != nil {
		return ext.GetContextInfo()
	}
	if img := msg.GetImageMessage(); img != nil && img.GetContextInfo() != nil {
		return img.GetContextInfo()
	}
	if vid := msg.GetVideoMessage(); vid != nil && vid.GetContextInfo() != nil {
		return vid.GetContextInfo()
	}
	if aud := msg.GetAudioMessage(); aud != nil && aud.GetContextInfo() != nil {
		return aud.GetContextInfo()
	}
	if doc := msg.GetDocumentMessage(); doc != nil && doc.GetContextInfo() != nil {
		return doc.GetContextInfo()
	}
	if st := msg.GetStickerMessage(); st != nil && st.GetContextInfo() != nil {
		return st.GetContextInfo()
	}
	return nil
}

func (c *Context) GetQuotedMessage() *waProto.Message {
	ci := c.GetContextInfo()
	if ci != nil {
		return UnwrapMessage(ci.GetQuotedMessage())
	}
	return nil
}

func (c *Context) UploadMedia(data []byte, mediaType whatsmeow.MediaType, label string, timeout time.Duration) (whatsmeow.UploadResponse, error) {
	ctx := c.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	upCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	resp, err := c.Client.Upload(upCtx, data, mediaType)
	if err != nil {
		return resp, fmt.Errorf("upload %s gagal: %w", label, err)
	}
	return resp, nil
}

func (c *Context) ReplyContextInfo(mentions ...string) *waProto.ContextInfo {
	var participant *string
	if c.IsGroup {
		participant = proto.String(c.Event.Info.Sender.ToNonAD().String())
	}
	ci := &waProto.ContextInfo{
		StanzaID:      proto.String(c.Event.Info.ID),
		Participant:   participant,
		QuotedMessage: c.Event.Message,
	}
	if len(mentions) > 0 {
		ci.MentionedJID = mentions
	}
	return ci
}

func (c *Context) sendImage(data []byte, mimeType, caption string, reply bool, mentions ...string) error {
	if mimeType == "" {
		mimeType = "image/jpeg"
	}
	resp, err := c.UploadMedia(data, whatsmeow.MediaImage, "gambar", 60*time.Second)
	if err != nil {
		return err
	}
	img := &waProto.ImageMessage{
		Caption:       proto.String(caption),
		Mimetype:      proto.String(mimeType),
		URL:           &resp.URL,
		DirectPath:    &resp.DirectPath,
		MediaKey:      resp.MediaKey,
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    &resp.FileLength,
	}
	if reply {
		img.ContextInfo = c.ReplyContextInfo(mentions...)
	}
	return c.SendInternal(c.Chat, &waProto.Message{ImageMessage: img})
}

func (c *Context) SendImage(data []byte, mimeType, caption string) error {
	return c.sendImage(data, mimeType, caption, false)
}

func (c *Context) ReplyImage(data []byte, mimeType, caption string, mentions ...string) error {
	return c.sendImage(data, mimeType, caption, true, mentions...)
}

func (c *Context) sendAudio(data []byte, mimeType string, isPtt bool, reply bool, seconds ...uint32) error {
	if mimeType == "" {
		mimeType = "audio/ogg; codecs=opus"
	}
	resp, err := c.UploadMedia(data, whatsmeow.MediaAudio, "audio", 60*time.Second)
	if err != nil {
		return err
	}
	var sec *uint32
	if len(seconds) > 0 && seconds[0] > 0 {
		sec = proto.Uint32(seconds[0])
	}
	audio := &waProto.AudioMessage{
		Mimetype:      proto.String(mimeType),
		PTT:           proto.Bool(isPtt),
		URL:           &resp.URL,
		DirectPath:    &resp.DirectPath,
		MediaKey:      resp.MediaKey,
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    &resp.FileLength,
		Seconds:       sec,
	}
	if reply {
		audio.ContextInfo = c.ReplyContextInfo()
	}
	return c.SendInternal(c.Chat, &waProto.Message{AudioMessage: audio})
}

func (c *Context) SendAudio(data []byte, mimeType string, isPtt bool, seconds ...uint32) error {
	return c.sendAudio(data, mimeType, isPtt, false, seconds...)
}

func (c *Context) ReplyAudio(data []byte, mimeType string, isPtt bool, seconds ...uint32) error {
	return c.sendAudio(data, mimeType, isPtt, true, seconds...)
}

func (c *Context) sendVideo(data []byte, mimeType, caption string, reply bool) error {
	if mimeType == "" {
		mimeType = "video/mp4"
	}
	timeout := 60 * time.Second
	if reply {
		timeout = 90 * time.Second
	}
	resp, err := c.UploadMedia(data, whatsmeow.MediaVideo, "video", timeout)
	if err != nil {
		return err
	}
	video := &waProto.VideoMessage{
		Caption:       proto.String(caption),
		Mimetype:      proto.String(mimeType),
		URL:           &resp.URL,
		DirectPath:    &resp.DirectPath,
		MediaKey:      resp.MediaKey,
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    &resp.FileLength,
	}
	if reply {
		video.ContextInfo = c.ReplyContextInfo()
	}
	return c.SendInternal(c.Chat, &waProto.Message{VideoMessage: video})
}

func (c *Context) SendVideo(data []byte, mimeType, caption string) error {
	return c.sendVideo(data, mimeType, caption, false)
}

func (c *Context) ReplyVideo(data []byte, mimeType, caption string) error {
	return c.sendVideo(data, mimeType, caption, true)
}

func (c *Context) sendDocument(data []byte, fileName, mimeType, caption string, reply bool) error {
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	timeout := 60 * time.Second
	if reply {
		timeout = 90 * time.Second
	}
	resp, err := c.UploadMedia(data, whatsmeow.MediaDocument, "dokumen", timeout)
	if err != nil {
		return err
	}
	doc := &waProto.DocumentMessage{
		Title:         proto.String(fileName),
		FileName:      proto.String(fileName),
		Caption:       proto.String(caption),
		Mimetype:      proto.String(mimeType),
		URL:           &resp.URL,
		DirectPath:    &resp.DirectPath,
		MediaKey:      resp.MediaKey,
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    &resp.FileLength,
	}
	if reply {
		doc.ContextInfo = c.ReplyContextInfo()
	}
	return c.SendInternal(c.Chat, &waProto.Message{DocumentMessage: doc})
}

func (c *Context) SendDocument(data []byte, fileName, mimeType, caption string) error {
	return c.sendDocument(data, fileName, mimeType, caption, false)
}

func (c *Context) ReplyDocument(data []byte, fileName, mimeType, caption string) error {
	return c.sendDocument(data, fileName, mimeType, caption, true)
}

func (c *Context) sendSticker(data []byte, isAnimated bool, reply bool) error {
	resp, err := c.UploadMedia(data, whatsmeow.MediaImage, "stiker", 60*time.Second)
	if err != nil {
		return err
	}
	sticker := &waProto.StickerMessage{
		Mimetype:      proto.String("image/webp"),
		URL:           &resp.URL,
		DirectPath:    &resp.DirectPath,
		MediaKey:      resp.MediaKey,
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    &resp.FileLength,
		IsAnimated:    proto.Bool(isAnimated),
	}
	if reply {
		sticker.ContextInfo = c.ReplyContextInfo()
	}
	return c.SendInternal(c.Chat, &waProto.Message{StickerMessage: sticker})
}

func (c *Context) SendSticker(data []byte, isAnimated bool) error {
	return c.sendSticker(data, isAnimated, false)
}

func (c *Context) ReplySticker(data []byte, isAnimated bool) error {
	return c.sendSticker(data, isAnimated, true)
}
