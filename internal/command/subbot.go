package command

import (
	"context"
	"time"
)

type SubBotInfo struct {
	Phone       string
	Connected   bool
	Paired      bool
	IsPublic    bool
	StartedAt   time.Time
	RequestedBy string
}

type SubBotManager interface {
	StartPairing(ctx context.Context, phone, requestedBy string) (pairingCode string, err error)
	Stop(phone string, deleteSession bool) error
	List() []SubBotInfo
	MaxSubBots() int
}
