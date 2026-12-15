package group_test

import (
	"gowa/cmd/group/shared"
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func TestCleanGroupPhone(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"0812-3456-7890", "6281234567890"},
		{"81234567890", "6281234567890"},
		{"+62 882-3033-4653", "6288230334653"},
		{"abc", ""},
	}
	for _, tc := range tests {
		if got := shared.CleanGroupPhone(tc.in); got != tc.want {
			t.Errorf("cleanGroupPhone(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMatchesAnyUserAndCollectMentions(t *testing.T) {
	p1 := types.GroupParticipant{
		JID:         types.NewJID("123456", types.HiddenUserServer),
		LID:         types.NewJID("123456", types.HiddenUserServer),
		PhoneNumber: types.NewJID("628111111111", types.DefaultUserServer),
		IsAdmin:     true,
	}
	p2 := types.GroupParticipant{
		JID: types.NewJID("628222222222", types.DefaultUserServer),
	}

	if !shared.MatchesAnyUser(p1, "123456") {
		t.Error("expected match on LID user")
	}
	if !shared.MatchesAnyUser(p1, "628111111111") {
		t.Error("expected match on PhoneNumber user")
	}
	if shared.MatchesAnyUser(p1, "999999") {
		t.Error("unexpected match for unrelated user")
	}

	info := &types.GroupInfo{Participants: []types.GroupParticipant{p1, p2}}
	mentions := shared.CollectAllMentions(info)
	if len(mentions) != 2 {
		t.Fatalf("collectAllMentions len = %d, want 2", len(mentions))
	}
}
