package button

import (
	"gowa/internal/command"

	"encoding/json"
	"fmt"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

// NativeFlowButton is one interactive native-flow button. Name is the
// flow name (quick_reply, single_select, cta_url, ...) and Params is
// JSON-encoded into buttonParamsJson.
type NativeFlowButton struct {
	Name   string
	Params any
}

// BuildInteractiveMessage builds a native-flow interactiveMessage.
// messageVersion 1 is required for WhatsApp clients to treat the
// buttons as tappable.
func BuildInteractiveMessage(body, footer string, buttons []NativeFlowButton, header *waProto.InteractiveMessage_Header, contextInfo *waProto.ContextInfo) (*waProto.Message, error) {
	nfButtons := make([]*waProto.InteractiveMessage_NativeFlowMessage_NativeFlowButton, 0, len(buttons))
	for _, b := range buttons {
		params, err := json.Marshal(b.Params)
		if err != nil {
			return nil, fmt.Errorf("encode params button %s: %w", b.Name, err)
		}
		nfButtons = append(nfButtons, &waProto.InteractiveMessage_NativeFlowMessage_NativeFlowButton{
			Name:             proto.String(b.Name),
			ButtonParamsJSON: proto.String(string(params)),
		})
	}

	interactive := &waProto.InteractiveMessage{
		Header:      header,
		Body:        &waProto.InteractiveMessage_Body{Text: proto.String(body)},
		ContextInfo: contextInfo,
		InteractiveMessage: &waProto.InteractiveMessage_NativeFlowMessage_{
			NativeFlowMessage: &waProto.InteractiveMessage_NativeFlowMessage{
				Buttons:        nfButtons,
				MessageVersion: proto.Int32(1),
			},
		},
	}
	if footer != "" {
		interactive.Footer = &waProto.InteractiveMessage_Footer{Text: proto.String(footer)}
	}

	return &waProto.Message{
		MessageContextInfo: &waProto.MessageContextInfo{
			DeviceListMetadata:        &waProto.DeviceListMetadata{},
			DeviceListMetadataVersion: proto.Int32(2),
		},
		InteractiveMessage: interactive,
	}, nil
}

// NativeFlowBizNode is the companion node WhatsApp requires on the
// stanza for native-flow interactive messages. whatsmeow only builds
// the biz node for buttons/list messages, not interactiveMessage, so
// without this the server silently drops the message.
func NativeFlowBizNode() []waBinary.Node {
	return []waBinary.Node{{
		Tag: "biz",
		Content: []waBinary.Node{{
			Tag:   "interactive",
			Attrs: waBinary.Attrs{"type": "native_flow", "v": "1"},
			Content: []waBinary.Node{{
				Tag:   "native_flow",
				Attrs: waBinary.Attrs{"v": "9", "name": "mixed"},
			}},
		}},
	}}
}

// ReplyButtons replies quoting the triggering message with a native-flow
// button card and no header. The interactive message is wrapped in
// viewOnce like ReplyInteractive, and the biz companion node is attached
// so WhatsApp actually delivers it.
func Reply(c *command.Context, body, footer string, buttons []NativeFlowButton) error {
	inner, err := BuildInteractiveMessage(body, footer, buttons, nil, c.ReplyContextInfo())
	if err != nil {
		return err
	}
	msg := &waProto.Message{
		ViewOnceMessage: &waProto.FutureProofMessage{Message: inner},
	}
	nodes := NativeFlowBizNode()
	return c.SendInternalExtra(c.Chat, msg, whatsmeow.SendRequestExtra{AdditionalNodes: &nodes})
}
