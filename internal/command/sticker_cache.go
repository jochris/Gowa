package command

import (
	"sync"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

var lastStickers sync.Map // chat JID -> *waProto.Message

func RememberSticker(chat string, msg *waProto.Message) {
	msg = UnwrapMessage(msg)
	if chat == "" || msg == nil || msg.GetStickerMessage() == nil {
		return
	}
	lastStickers.Store(chat, proto.Clone(msg))
}

func LastSticker(chat string) *waProto.Message {
	value, ok := lastStickers.Load(chat)
	if !ok {
		return nil
	}
	msg, _ := value.(*waProto.Message)
	if msg == nil {
		return nil
	}
	return proto.Clone(msg).(*waProto.Message)
}
