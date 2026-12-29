package event

import (
	"context"
	"sync"
	"time"

	"gowa/internal/util"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

const presenceInterval = 4 * time.Minute

type PresenceKeeper struct {
	mu        sync.Mutex
	cancel    context.CancelFunc
	interval  time.Duration
	send      func(context.Context) error
	connected func() bool
	logPrefix string
}

func NewPresenceKeeper(interval time.Duration, send func(context.Context) error, connected func() bool, logPrefix string) *PresenceKeeper {
	if interval <= 0 {
		interval = presenceInterval
	}
	return &PresenceKeeper{interval: interval, send: send, connected: connected, logPrefix: logPrefix}
}

func newClientPresenceKeeper(client *whatsmeow.Client, logPrefix string) *PresenceKeeper {
	if client == nil {
		return NewPresenceKeeper(presenceInterval, nil, nil, logPrefix)
	}
	return NewPresenceKeeper(presenceInterval, func(ctx context.Context) error {
		return client.SendPresence(ctx, types.PresenceAvailable)
	}, client.IsConnected, logPrefix)
}

func (p *PresenceKeeper) Start() {
	if p == nil || p.send == nil {
		return
	}
	p.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	p.mu.Lock()
	p.cancel = cancel
	p.mu.Unlock()
	go p.loop(ctx)
}

func (p *PresenceKeeper) Stop() {
	if p == nil {
		return
	}
	p.mu.Lock()
	cancel := p.cancel
	p.cancel = nil
	p.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (p *PresenceKeeper) loop(ctx context.Context) {
	p.sendNow(ctx, true)
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.sendNow(ctx, false)
		}
	}
}

func (p *PresenceKeeper) sendNow(ctx context.Context, first bool) {
	if p.connected != nil && !p.connected() {
		return
	}
	sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := p.send(sendCtx); err != nil {
		if ctx.Err() == nil {
			util.Warn("Presence", "%sGagal mengirim status aktif: %v", p.logPrefix, err)
		}
		return
	}
	if first {
		util.Success("Presence", "%sStatus aktif terkirim, diperbarui tiap %s", p.logPrefix, p.interval)
	}
}
