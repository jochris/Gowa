package bot_test

import (
	"gowa/internal/bot/event"
	"sync/atomic"
	"testing"
	"time"

	"gowa/internal/command"

	"go.mau.fi/whatsmeow/types"
)

func TestParseCommandInput(t *testing.T) {
	command.Register(&command.Command{
		Name:    "pingtest",
		Cmd:     "pingtest",
		Categ:   "general",
		Execute: func(ctx *command.Context) error { return nil },
	})

	tests := []struct {
		name        string
		raw         string
		prefix      string
		isOwner     bool
		wantTrigger string
		wantArgsLen int
		wantRawArgs string
		wantShort   bool
		wantOK      bool
	}{
		{"prefixed normal", ".pingtest hello world", ".", false, "pingtest", 2, "hello world", false, true},
		{"owner shell shortcut", "$ ls -la", ".", true, "$", 2, "ls -la", true, true},
		{"non-owner shell blocked", "$ ls -la", ".", false, "", 0, "", false, false},
		{"owner prefixless command", "pingtest arg1", ".", true, "pingtest", 1, "arg1", true, true},
		{"non-owner prefixless ignored", "pingtest arg1", ".", false, "", 0, "", false, false},
		{"empty input", "   ", ".", true, "", 0, "", false, false},
		{"prefix only", ".", ".", true, "", 0, "", false, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			trig, args, rawArgs, isShort, ok := event.ParseCommandInput(tc.raw, tc.prefix, tc.isOwner)
			if ok != tc.wantOK || trig != tc.wantTrigger || len(args) != tc.wantArgsLen || rawArgs != tc.wantRawArgs || isShort != tc.wantShort {
				t.Errorf("got (%q, %v, %q, %v, %v), want (%q, len=%d, %q, %v, %v)",
					trig, args, rawArgs, isShort, ok,
					tc.wantTrigger, tc.wantArgsLen, tc.wantRawArgs, tc.wantShort, tc.wantOK)
			}
		})
	}
}

func TestIsDeleteReaction(t *testing.T) {
	if !event.IsDeleteReaction("❌", "❌") {
		t.Error("expected ❌ to match")
	}
	if !event.IsDeleteReaction("✖️", "❌") {
		t.Error("expected ✖️ to match default ❌")
	}
	if !event.IsDeleteReaction("x", "") {
		t.Error("expected x to match empty default")
	}
	if event.IsDeleteReaction("👍", "❌") {
		t.Error("expected 👍 not to match ❌")
	}
	if event.IsDeleteReaction("", "❌") {
		t.Error("expected empty reaction not to match")
	}
}

func TestResolveReactionTarget(t *testing.T) {
	ownID := types.NewJID("628000000001", types.DefaultUserServer)
	ownLID := types.NewJID("1234567890", types.HiddenUserServer)
	peerJID := types.NewJID("628111111111", types.DefaultUserServer)
	otherJID := types.NewJID("628222222222", types.DefaultUserServer)
	groupJID := types.NewJID("120363000000000", types.GroupServer)

	t.Run("private: bot reacts to own message", func(t *testing.T) {
		isBot, sender := event.ResolveReactionTarget(false, true, true, "", ownID, peerJID, ownID, ownLID)
		if !isBot || !sender.IsEmpty() {
			t.Errorf("got (%v, %s), want (true, empty)", isBot, sender)
		}
	})

	t.Run("private: bot reacts to peer message", func(t *testing.T) {
		isBot, sender := event.ResolveReactionTarget(false, true, false, "", ownID, peerJID, ownID, ownLID)
		if isBot || sender != peerJID {
			t.Errorf("got (%v, %s), want (false, %s)", isBot, sender, peerJID)
		}
	})

	t.Run("private: peer reacts to bot message", func(t *testing.T) {
		isBot, sender := event.ResolveReactionTarget(false, false, false, "", peerJID, peerJID, ownID, ownLID)
		if !isBot || !sender.IsEmpty() {
			t.Errorf("got (%v, %s), want (true, empty)", isBot, sender)
		}
	})

	t.Run("private: peer reacts to own message", func(t *testing.T) {
		isBot, sender := event.ResolveReactionTarget(false, false, true, "", peerJID, peerJID, ownID, ownLID)
		if isBot || sender != peerJID {
			t.Errorf("got (%v, %s), want (false, %s)", isBot, sender, peerJID)
		}
	})

	t.Run("group: peer reacts to bot message via LID participant", func(t *testing.T) {
		isBot, sender := event.ResolveReactionTarget(true, false, false, ownLID.String(), peerJID, groupJID, ownID, ownLID)
		if !isBot || !sender.IsEmpty() {
			t.Errorf("got (%v, %s), want (true, empty)", isBot, sender)
		}
	})

	t.Run("group: peer reacts to other user message", func(t *testing.T) {
		isBot, sender := event.ResolveReactionTarget(true, false, false, otherJID.String(), peerJID, groupJID, ownID, ownLID)
		if isBot || sender != otherJID {
			t.Errorf("got (%v, %s), want (false, %s)", isBot, sender, otherJID)
		}
	})

	t.Run("group: peer reacts to their own message (key.FromMe=true, no participant)", func(t *testing.T) {
		isBot, sender := event.ResolveReactionTarget(true, false, true, "", peerJID, groupJID, ownID, ownLID)
		if isBot || sender != peerJID {
			t.Errorf("got (%v, %s), want (false, %s)", isBot, sender, peerJID)
		}
	})
}

func TestWorkerPoolBoundedAndShutdown(t *testing.T) {
	pool := event.NewWorkerPool(2)

	gate := make(chan struct{})
	started := make(chan struct{}, 20)
	var ran atomic.Int32

	blockingCmd := &command.Command{
		Name: "block",
		Execute: func(ctx *command.Context) error {
			started <- struct{}{}
			<-gate
			ran.Add(1)
			return nil
		},
	}

	for i := 0; i < pool.Workers(); i++ {
		if !pool.Submit(blockingCmd, nil, "block") {
			t.Fatalf("expected worker slot %d to accept job", i)
		}
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for workers to start")
		}
	}

	for i := 0; i < 2; i++ {
		if !pool.Submit(blockingCmd, nil, "block") {
			t.Fatalf("expected queue slot %d to accept job", i)
		}
	}

	if pool.Submit(blockingCmd, nil, "block") {
		t.Fatal("expected Submit to return false when worker pool queue is full")
	}

	close(gate)
	pool.Stop()

	expected := int32(pool.Workers() + 2)
	if got := ran.Load(); got != expected {
		t.Errorf("ran = %d, want %d", got, expected)
	}

	if pool.Submit(blockingCmd, nil, "block") {
		t.Fatal("expected Submit after Stop to return false")
	}
}

func TestCleanPhoneNumberAndFormatPairingCode(t *testing.T) {
	if got := event.CleanPhoneNumber("0812-3456-7890"); got != "6281234567890" {
		t.Errorf("cleanPhoneNumber = %q, want 6281234567890", got)
	}
	if got := event.CleanPhoneNumber("+62 895 4166 02000"); got != "62895416602000" {
		t.Errorf("cleanPhoneNumber = %q, want 62895416602000", got)
	}
	if got := event.FormatPairingCode("ABCD1234"); got != "ABCD-1234" {
		t.Errorf("formatPairingCode = %q, want ABCD-1234", got)
	}
}
