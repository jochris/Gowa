package command

import (
	"context"
	"fmt"
	"time"

	"gowa/internal/storage"
	"gowa/internal/util"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

type Command struct {
	Name    string
	Cmd     string
	Categ   string
	Desc    string
	Alias   []string
	Execute func(ctx *Context) error
}

type Context struct {
	Ctx          context.Context
	Client       *whatsmeow.Client
	Event        *events.Message
	Sender       types.JID
	SenderPN     types.JID
	Chat         types.JID
	IsGroup      bool
	IsFromMe     bool
	IsOwner      bool
	IsSubBot     bool
	SubBotID     string
	Command      string
	Args         []string
	RawArgs      string
	OriginalText string
	TriggerKind  string
	BotPrefix    string
	Config       *storage.Config
	SentCache    *SentCache
	SubBots      SubBotManager
	// LastStickerMessage is the most recent sticker seen in this chat.
	LastStickerMessage *waProto.Message
}

func (c *Context) SendInternal(target types.JID, msg *waProto.Message) error {
	_, err := c.sendInternalWithID(target, msg)
	return err
}

func (c *Context) SendInternalExtra(target types.JID, msg *waProto.Message, extra whatsmeow.SendRequestExtra) error {
	ctx := c.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	sendCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	resp, err := c.Client.SendMessage(sendCtx, target.ToNonAD(), msg, extra)
	if err != nil {
		util.Error("Send", "Gagal mengirim pesan ke %s: %v", target.ToNonAD(), err)
		return err
	}
	if c.SentCache != nil && resp.ID != "" {
		c.SentCache.Add(string(resp.ID))
	}
	return nil
}

func (c *Context) sendInternalWithID(target types.JID, msg *waProto.Message) (types.MessageID, error) {
	ctx := c.Ctx
	if ctx == nil {
		ctx = context.Background()
	}

	sendCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	start := time.Now()
	resp, err := c.Client.SendMessage(sendCtx, target.ToNonAD(), msg)
	elapsed := time.Since(start)
	if err == nil {
		if c.SentCache != nil && resp.ID != "" {
			c.SentCache.Add(string(resp.ID))
		}
		if elapsed > 1500*time.Millisecond {
			dt := resp.DebugTimings
			util.Warn("SlowSend", "Kirim ke %s memakan %v (queue=%v lid=%v parts=%v devs=%v grpEnc=%v peerEnc=%v send=%v resp=%v)",
				target.ToNonAD().User,
				elapsed.Round(time.Millisecond),
				dt.Queue.Round(time.Millisecond),
				dt.LIDFetch.Round(time.Millisecond),
				dt.GetParticipants.Round(time.Millisecond),
				dt.GetDevices.Round(time.Millisecond),
				dt.GroupEncrypt.Round(time.Millisecond),
				dt.PeerEncrypt.Round(time.Millisecond),
				dt.Send.Round(time.Millisecond),
				dt.Resp.Round(time.Millisecond),
			)
		}
		return resp.ID, nil
	}
	util.Error("Send", "Gagal mengirim pesan ke %s: %v", target.ToNonAD(), err)
	return "", err
}

func (c *Context) Reply(text string) error {
	var participant *string
	if c.IsGroup {
		p := c.Event.Info.Sender.ToNonAD().String()
		participant = proto.String(p)
	}

	msg := &waProto.Message{
		ExtendedTextMessage: &waProto.ExtendedTextMessage{
			Text: proto.String(text),
			ContextInfo: &waProto.ContextInfo{
				StanzaID:      proto.String(c.Event.Info.ID),
				Participant:   participant,
				QuotedMessage: c.Event.Message,
			},
		},
	}

	return c.SendInternal(c.Chat, msg)
}

func (c *Context) ReplyWithID(text string) (types.MessageID, error) {
	var participant *string
	if c.IsGroup {
		p := c.Event.Info.Sender.ToNonAD().String()
		participant = proto.String(p)
	}

	msg := &waProto.Message{
		ExtendedTextMessage: &waProto.ExtendedTextMessage{
			Text: proto.String(text),
			ContextInfo: &waProto.ContextInfo{
				StanzaID:      proto.String(c.Event.Info.ID),
				Participant:   participant,
				QuotedMessage: c.Event.Message,
			},
		},
	}

	return c.sendInternalWithID(c.Chat, msg)
}

func (c *Context) EditMessage(messageID types.MessageID, text string) error {
	edit := c.Client.BuildEdit(c.Chat.ToNonAD(), messageID, &waProto.Message{
		ExtendedTextMessage: &waProto.ExtendedTextMessage{
			Text: proto.String(text),
		},
	})
	return c.SendInternal(c.Chat, edit)
}

func (c *Context) ReplyWithMentions(text string, mentions ...string) error {
	var participant *string
	if c.IsGroup {
		p := c.Event.Info.Sender.ToNonAD().String()
		participant = proto.String(p)
	}

	ci := &waProto.ContextInfo{
		StanzaID:      proto.String(c.Event.Info.ID),
		Participant:   participant,
		QuotedMessage: c.Event.Message,
	}
	if len(mentions) > 0 {
		ci.MentionedJID = mentions
	}

	msg := &waProto.Message{
		ExtendedTextMessage: &waProto.ExtendedTextMessage{
			Text:        proto.String(text),
			ContextInfo: ci,
		},
	}

	return c.SendInternal(c.Chat, msg)
}

func (c *Context) ReplyInteractive(interactive *waProto.InteractiveMessage) error {
	var participant *string
	if c.IsGroup {
		p := c.Event.Info.Sender.ToNonAD().String()
		participant = proto.String(p)
	}

	if interactive.ContextInfo == nil {
		interactive.ContextInfo = &waProto.ContextInfo{
			StanzaID:      proto.String(c.Event.Info.ID),
			Participant:   participant,
			QuotedMessage: c.Event.Message,
		}
	}

	msg := &waProto.Message{
		ViewOnceMessage: &waProto.FutureProofMessage{
			Message: &waProto.Message{
				MessageContextInfo: &waProto.MessageContextInfo{
					DeviceListMetadata:        &waProto.DeviceListMetadata{},
					DeviceListMetadataVersion: proto.Int32(2),
				},
				InteractiveMessage: interactive,
			},
		},
	}

	return c.SendInternal(c.Chat, msg)
}

func (c *Context) Send(text string) error {
	msg := &waProto.Message{
		Conversation: proto.String(text),
	}
	return c.SendInternal(c.Chat, msg)
}

func (c *Context) SendTo(jid types.JID, text string) error {
	msg := &waProto.Message{
		Conversation: proto.String(text),
	}
	return c.SendInternal(jid, msg)
}

func (c *Context) Typing() {
	ctx := c.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		typeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		util.WarnErr("Presence", "Gagal mengirim status mengetik", c.Client.SendChatPresence(typeCtx, c.Chat.ToNonAD(), types.ChatPresenceComposing, types.ChatPresenceMediaText))
	}()
}

func (c *Context) ResolvePN(lid types.JID) (types.JID, error) {
	if lid.Server != types.HiddenUserServer {
		return lid, nil
	}
	ctx := c.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if c.Client.Store != nil {
		alt, err := c.Client.Store.GetAltJID(ctx, lid)
		if err == nil && !alt.IsEmpty() {
			return alt, nil
		}
	}
	return types.EmptyJID, fmt.Errorf("nomor telepon untuk LID %s tidak ditemukan di database", lid)
}

func (c *Context) ResolveLID(pn types.JID) (types.JID, error) {
	if pn.Server == types.HiddenUserServer {
		return pn, nil
	}
	ctx := c.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if c.Client.Store != nil {
		alt, err := c.Client.Store.GetAltJID(ctx, pn)
		if err == nil && !alt.IsEmpty() {
			return alt, nil
		}
	}
	return types.EmptyJID, fmt.Errorf("LID untuk nomor %s tidak ditemukan di database", pn)
}
