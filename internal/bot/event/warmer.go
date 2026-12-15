package event

import (
	"context"
	"sync"
	"time"

	"gowa/internal/util"

	"go.mau.fi/whatsmeow"
)

type groupWarmer struct {
	mu    sync.Mutex
	timer *time.Timer
	ran   bool
	tag   string
}

func newGroupWarmer(tag string) *groupWarmer {
	if tag == "" {
		tag = "WARMER"
	}
	return &groupWarmer{tag: tag}
}

func (w *groupWarmer) Schedule(client *whatsmeow.Client, delay time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.ran {
		return
	}
	if w.timer != nil {
		w.timer.Stop()
	}

	w.timer = time.AfterFunc(delay, func() {
		w.mu.Lock()
		if w.ran {
			w.mu.Unlock()
			return
		}
		w.ran = true
		w.mu.Unlock()

		w.run(client)
	})
}

func (w *groupWarmer) Cancel() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
	w.ran = true
}

func (w *groupWarmer) run(client *whatsmeow.Client) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	groups, err := client.GetJoinedGroups(ctx)
	if err != nil {
		util.Warn(w.tag, "Gagal mengambil daftar grup: %v", err)
		return
	}

	if len(groups) == 0 {
		util.Info(w.tag, "Bot belum terdaftar di grup manapun.")
		return
	}

	totalParticipants := 0
	for _, group := range groups {
		if len(group.Participants) > 0 {
			totalParticipants += len(group.Participants)
		} else {
			totalParticipants += group.ParticipantCount
		}
	}

	util.Success(w.tag, "Selesai! %d grup & %d anggota siap di RAM.", len(groups), totalParticipants)
}
