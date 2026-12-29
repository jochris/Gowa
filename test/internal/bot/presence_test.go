package bot_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"gowa/internal/bot/event"
)

func TestPresenceKeeperSendsPeriodicallyAndStops(t *testing.T) {
	var sends atomic.Int32
	keeper := event.NewPresenceKeeper(20*time.Millisecond, func(context.Context) error {
		sends.Add(1)
		return nil
	}, func() bool { return true }, "")
	keeper.Start()
	time.Sleep(75 * time.Millisecond)
	keeper.Stop()
	got := sends.Load()
	if got < 3 {
		t.Fatalf("expected at least 3 presence sends, got %d", got)
	}
	time.Sleep(50 * time.Millisecond)
	if sends.Load() != got {
		t.Fatalf("presence kept sending after stop: %d -> %d", got, sends.Load())
	}
}

func TestPresenceKeeperSkipsWhenDisconnected(t *testing.T) {
	var sends atomic.Int32
	keeper := event.NewPresenceKeeper(10*time.Millisecond, func(context.Context) error {
		sends.Add(1)
		return nil
	}, func() bool { return false }, "")
	keeper.Start()
	time.Sleep(35 * time.Millisecond)
	keeper.Stop()
	if sends.Load() != 0 {
		t.Fatalf("expected no presence sends while disconnected, got %d", sends.Load())
	}
}
