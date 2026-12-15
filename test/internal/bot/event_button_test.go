package bot_test

import (
	"gowa/internal/bot/event"
	"testing"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestExtractButtonResponse(t *testing.T) {
	cases := []struct {
		name string
		msg  *waProto.Message
		want string
	}{
		{
			name: "interactive",
			msg: &waProto.Message{InteractiveResponseMessage: &waProto.InteractiveResponseMessage{
				InteractiveResponseMessage: &waProto.InteractiveResponseMessage_NativeFlowResponseMessage_{
					NativeFlowResponseMessage: &waProto.InteractiveResponseMessage_NativeFlowResponseMessage{
						Name:       proto.String("quick_reply"),
						ParamsJSON: proto.String(`{"id":".ping"}`),
					},
				},
			}},
			want: ".ping",
		},
		{
			name: "buttons",
			msg: &waProto.Message{ButtonsResponseMessage: &waProto.ButtonsResponseMessage{
				SelectedButtonID: proto.String(".menu"),
			}},
			want: ".menu",
		},
		{
			name: "list",
			msg: &waProto.Message{ListResponseMessage: &waProto.ListResponseMessage{
				SingleSelectReply: &waProto.ListResponseMessage_SingleSelectReply{
					SelectedRowID: proto.String(".menu"),
				},
			}},
			want: ".menu",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := event.ExtractMessageText(tc.msg); got != tc.want {
				t.Fatalf("extractMessageText = %q, mau %q", got, tc.want)
			}
		})
	}
}
