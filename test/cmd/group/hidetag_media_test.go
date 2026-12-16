package group_test

import (
	"testing"

	"gowa/cmd/group"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestDetectQuotedMedia(t *testing.T) {
	tests := []struct {
		name string
		msg  *waProto.Message
		kind group.QuotedMediaKind
		mime string
		ok   bool
	}{
		{"image", &waProto.Message{ImageMessage: &waProto.ImageMessage{Mimetype: proto.String("image/png"), Caption: proto.String("halo")}}, group.QuotedMediaImage, "image/png", true},
		{"video", &waProto.Message{VideoMessage: &waProto.VideoMessage{Mimetype: proto.String("video/mp4"), Seconds: proto.Uint32(9)}}, group.QuotedMediaVideo, "video/mp4", true},
		{"audio ptt", &waProto.Message{AudioMessage: &waProto.AudioMessage{Mimetype: proto.String("audio/ogg; codecs=opus"), PTT: proto.Bool(true), Seconds: proto.Uint32(3)}}, group.QuotedMediaAudio, "audio/ogg; codecs=opus", true},
		{"text", &waProto.Message{Conversation: proto.String("halo")}, "", "", false},
		{"nil", nil, "", "", false},
	}
	for _, tc := range tests {
		media, ok := group.DetectQuotedMedia(tc.msg)
		if ok != tc.ok {
			t.Fatalf("%s: ok=%v want %v", tc.name, ok, tc.ok)
		}
		if !ok {
			continue
		}
		if media.Kind != tc.kind || media.Mimetype != tc.mime {
			t.Errorf("%s: got %s %s", tc.name, media.Kind, media.Mimetype)
		}
	}
	audio, _ := group.DetectQuotedMedia(&waProto.Message{AudioMessage: &waProto.AudioMessage{PTT: proto.Bool(true), Seconds: proto.Uint32(3)}})
	if !audio.PTT || audio.Seconds != 3 {
		t.Errorf("audio ptt/seconds not preserved: %+v", audio)
	}
}
