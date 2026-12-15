package event

import (
	"context"
	"encoding/json"
	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
	"gowa/internal/command"
	"gowa/internal/storage"
	"time"
)

func extractMessageContextInfo(msg *waProto.Message) *waProto.ContextInfo {
	msg = command.UnwrapMessage(msg)
	if msg == nil {
		return nil
	}
	switch {
	case msg.ExtendedTextMessage != nil:
		return msg.ExtendedTextMessage.GetContextInfo()
	case msg.ImageMessage != nil:
		return msg.ImageMessage.GetContextInfo()
	case msg.VideoMessage != nil:
		return msg.VideoMessage.GetContextInfo()
	case msg.AudioMessage != nil:
		return msg.AudioMessage.GetContextInfo()
	case msg.DocumentMessage != nil:
		return msg.DocumentMessage.GetContextInfo()
	case msg.StickerMessage != nil:
		return msg.StickerMessage.GetContextInfo()
	default:
		return nil
	}
}

func sendAFKReply(evt *events.Message, client *whatsmeow.Client, sentCache *command.SentCache, text string, mentions []string) {
	sendCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var participant *string
	if evt.Info.IsGroup {
		p := evt.Info.Sender.ToNonAD().String()
		participant = proto.String(p)
	}

	msg := &waProto.Message{
		ExtendedTextMessage: &waProto.ExtendedTextMessage{
			Text: proto.String(text),
			ContextInfo: &waProto.ContextInfo{
				StanzaID:      proto.String(evt.Info.ID),
				Participant:   participant,
				QuotedMessage: evt.Message,
				MentionedJID:  mentions,
			},
		},
	}

	resp, err := client.SendMessage(sendCtx, evt.Info.Chat.ToNonAD(), msg)
	if err == nil && sentCache != nil && resp.ID != "" {
		sentCache.Add(string(resp.ID))
	}
}

// extractButtonResponse returns the command text carried by a button,
// list, or native-flow response, plus the response kind for logging.
func extractButtonResponse(msg *waProto.Message) (string, string) {
	msg = command.UnwrapMessage(msg)
	if msg == nil {
		return "", ""
	}
	if resp := msg.GetInteractiveResponseMessage(); resp != nil {
		nf := resp.GetNativeFlowResponseMessage()
		if nf == nil || nf.GetParamsJSON() == "" {
			return "", ""
		}
		var params struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal([]byte(nf.GetParamsJSON()), &params); err != nil || params.ID == "" {
			return "", ""
		}
		return params.ID, "interactiveResponseMessage"
	}
	if resp := msg.GetButtonsResponseMessage(); resp != nil && resp.GetSelectedButtonID() != "" {
		return resp.GetSelectedButtonID(), "buttonsResponseMessage"
	}
	if resp := msg.GetListResponseMessage(); resp != nil {
		if row := resp.GetSingleSelectReply(); row != nil && row.GetSelectedRowID() != "" {
			return row.GetSelectedRowID(), "listResponseMessage"
		}
	}
	if resp := msg.GetTemplateButtonReplyMessage(); resp != nil && resp.GetSelectedID() != "" {
		return resp.GetSelectedID(), "templateButtonReplyMessage"
	}
	return "", ""
}

func ExtractMessageText(msg *waProto.Message) string {
	if msg == nil {
		return ""
	}
	if text, _ := extractButtonResponse(msg); text != "" {
		return text
	}
	msg = command.UnwrapMessage(msg)
	if msg == nil {
		return ""
	}
	if msg.Conversation != nil {
		return *msg.Conversation
	}
	if msg.ExtendedTextMessage != nil && msg.ExtendedTextMessage.Text != nil {
		return *msg.ExtendedTextMessage.Text
	}
	if msg.ImageMessage != nil && msg.ImageMessage.Caption != nil {
		return *msg.ImageMessage.Caption
	}
	if msg.VideoMessage != nil && msg.VideoMessage.Caption != nil {
		return *msg.VideoMessage.Caption
	}
	if msg.DocumentMessage != nil && msg.DocumentMessage.Caption != nil {
		return *msg.DocumentMessage.Caption
	}
	return ""
}

func resolveSenderInfo(ctx context.Context, evt *events.Message, client *whatsmeow.Client, cfg *storage.Config) (types.JID, string, bool) {
	senderJID := evt.Info.Sender
	senderAlt := evt.Info.SenderAlt

	pnJID := senderJID
	if senderJID.Server == types.HiddenUserServer {
		if senderAlt.Server == types.DefaultUserServer {
			pnJID = senderAlt
		} else if client.Store != nil {
			if alt, err := client.Store.GetAltJID(ctx, senderJID); err == nil && !alt.IsEmpty() && alt.Server == types.DefaultUserServer {
				pnJID = alt
			}
		}
	}

	senderNumber := CleanPhoneNumber(pnJID.User)
	rawSenderUser := CleanPhoneNumber(senderJID.User)
	isOwner := evt.Info.IsFromMe

	if !isOwner && client.Store != nil {
		if client.Store.ID != nil {
			botUser := CleanPhoneNumber(client.Store.ID.User)
			if senderNumber == botUser || rawSenderUser == botUser {
				isOwner = true
			}
		}
		if !client.Store.LID.IsEmpty() {
			botLID := CleanPhoneNumber(client.Store.LID.User)
			if rawSenderUser == botLID || senderNumber == botLID {
				isOwner = true
			}
		}
	}

	if !isOwner {
		for _, num := range cfg.OwnerNumbers {
			cleanOwner := CleanPhoneNumber(num)
			if senderNumber == cleanOwner || rawSenderUser == cleanOwner {
				isOwner = true
				break
			}
		}
	}

	return pnJID, senderNumber, isOwner
}
